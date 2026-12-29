package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/topbtek/crypto-payment-service/internal/domain"
	"github.com/topbtek/crypto-payment-service/internal/repository"
	pkgcrypto "github.com/topbtek/crypto-payment-service/pkg/crypto"
	"go.uber.org/zap"
)

type WebhookService struct {
	repo      *repository.WebhookRepo
	merchants *repository.MerchantRepo
	http      *http.Client
	maxTries  int
	fallback  string
	log       *zap.Logger
}

func NewWebhookService(repo *repository.WebhookRepo, merchants *repository.MerchantRepo, maxTries int, fallback string, log *zap.Logger) *WebhookService {
	if maxTries < 1 {
		maxTries = 8
	}
	return &WebhookService{
		repo:      repo,
		merchants: merchants,
		http:      &http.Client{Timeout: 12 * time.Second},
		maxTries:  maxTries,
		fallback:  fallback,
		log:       log,
	}
}

func (s *WebhookService) EnqueuePayment(ctx context.Context, p domain.Payment) error {
	event, ok := domain.EventForStatus(p.Status)
	if !ok {
		return nil
	}
	m, err := s.merchants.Get(ctx, p.MerchantID)
	if err != nil || m.WebhookURL == "" {
		return err
	}
	payload := map[string]any{
		"id":                     p.ID,
		"event":                  string(event),
		"merchant_id":            p.MerchantID,
		"external_id":            p.ExternalID,
		"asset":                  p.AssetCode,
		"network":                p.Network,
		"amount":                 p.Amount.String(),
		"received_amount":        p.ReceivedAmount.String(),
		"address":                p.Address,
		"status":                 p.Status,
		"confirmations":          p.Confirmations,
		"required_confirmations": p.RequiredConfirmations,
		"tx_hash":                p.TxHash,
		"metadata":               p.Metadata,
		"created_at":             p.CreatedAt,
		"detected_at":            p.DetectedAt,
		"confirmed_at":           p.ConfirmedAt,
	}
	d := &domain.WebhookDelivery{
		MerchantID: p.MerchantID,
		PaymentID:  p.ID,
		Event:      event,
		Payload:    payload,
		URL:        m.WebhookURL,
	}
	return s.repo.Enqueue(ctx, d)
}

func (s *WebhookService) Drain(ctx context.Context) error {
	due, err := s.repo.Due(ctx, 25)
	if err != nil {
		return err
	}
	for _, d := range due {
		if err := s.deliver(ctx, d); err != nil && s.log != nil {
			s.log.Warn("webhook delivery", zap.String("id", d.ID), zap.Error(err))
		}
	}
	return nil
}

func (s *WebhookService) deliver(ctx context.Context, d domain.WebhookDelivery) error {
	m, err := s.merchants.Get(ctx, d.MerchantID)
	if err != nil {
		return err
	}
	secret := m.WebhookSecret
	if secret == "" {
		secret = s.fallback
	}
	body, err := json.Marshal(d.Payload)
	if err != nil {
		return err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := pkgcrypto.SignHMAC(secret, append([]byte(ts+"."), body...))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(body))
	if err != nil {
		return s.fail(ctx, d, 0, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CPS-Timestamp", ts)
	req.Header.Set("X-CPS-Signature", "sha256="+sig)
	req.Header.Set("X-CPS-Event", string(d.Event))
	req.Header.Set("User-Agent", "crypto-payment-service/1.0")

	resp, err := s.http.Do(req)
	if err != nil {
		return s.fail(ctx, d, 0, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.LimitReader(io.Discard, 1<<20), resp.Body)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return s.repo.MarkDelivered(ctx, d.ID, resp.StatusCode)
	}
	return s.fail(ctx, d, resp.StatusCode, fmt.Errorf("http %d", resp.StatusCode))
}

func (s *WebhookService) fail(ctx context.Context, d domain.WebhookDelivery, status int, cause error) error {
	attempts := d.Attempts + 1
	next := time.Now().UTC().Add(domain.Backoff(attempts))
	failed := attempts >= s.maxTries
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	return s.repo.MarkRetry(ctx, d.ID, attempts, status, msg, next, failed)
}

func (s *WebhookService) List(ctx context.Context, paymentID string) ([]domain.WebhookDelivery, error) {
	return s.repo.ListByPayment(ctx, paymentID)
}

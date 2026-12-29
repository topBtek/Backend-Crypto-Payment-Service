package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/topbtek/crypto-payment-service/internal/domain"
	"github.com/topbtek/crypto-payment-service/internal/repository"
	"github.com/topbtek/crypto-payment-service/internal/wallet"
	"github.com/topbtek/crypto-payment-service/pkg/money"
)

type PaymentService struct {
	payments   *repository.PaymentRepo
	txs        *repository.TxRepo
	assets     *repository.AssetRepo
	merchants  *repository.MerchantRepo
	webhooks   *WebhookService
	deriver    *wallet.Deriver
	defaultTTL time.Duration
	tolerance  int64
}

func NewPaymentService(
	payments *repository.PaymentRepo,
	txs *repository.TxRepo,
	assets *repository.AssetRepo,
	merchants *repository.MerchantRepo,
	webhooks *WebhookService,
	deriver *wallet.Deriver,
	ttl time.Duration,
	toleranceBPS int64,
) *PaymentService {
	return &PaymentService{
		payments:   payments,
		txs:        txs,
		assets:     assets,
		merchants:  merchants,
		webhooks:   webhooks,
		deriver:    deriver,
		defaultTTL: ttl,
		tolerance:  toleranceBPS,
	}
}

func (s *PaymentService) Create(ctx context.Context, in domain.CreatePayment) (*domain.Payment, error) {
	in.AssetCode = strings.ToUpper(strings.TrimSpace(in.AssetCode))
	in.Network = strings.ToLower(strings.TrimSpace(in.Network))
	if in.Amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount must be positive", domain.ErrInvalidInput)
	}
	if in.IdempotencyKey != "" {
		existing, err := s.payments.GetByIdempotency(ctx, in.MerchantID, in.IdempotencyKey)
		if err == nil {
			return existing, nil
		}
		if err != domain.ErrNotFound {
			return nil, err
		}
	}
	asset, err := s.assets.Get(ctx, in.AssetCode, in.Network)
	if err != nil {
		return nil, err
	}
	ttl := in.TTL
	if ttl <= 0 {
		ttl = s.defaultTTL
	}
	idx, err := s.merchants.NextAddressIndex(ctx, in.MerchantID, in.Network)
	if err != nil {
		return nil, err
	}
	addr, err := s.deriver.Derive(in.Network, idx)
	if err != nil {
		return nil, err
	}
	p := &domain.Payment{
		MerchantID:            in.MerchantID,
		ExternalID:            in.ExternalID,
		AssetCode:             asset.Code,
		Network:               asset.Network,
		Amount:                in.Amount.Truncate(int32(asset.Decimals)),
		Address:               addr,
		AddressIndex:          idx,
		Status:                domain.PaymentPending,
		RequiredConfirmations: asset.MinConfirmations,
		Metadata:              in.Metadata,
		IdempotencyKey:        in.IdempotencyKey,
		ExpiresAt:             time.Now().UTC().Add(ttl),
	}
	if err := s.payments.Create(ctx, p); err != nil {
		if err == domain.ErrConflict && in.IdempotencyKey != "" {
			return s.payments.GetByIdempotency(ctx, in.MerchantID, in.IdempotencyKey)
		}
		return nil, err
	}
	return p, nil
}

func (s *PaymentService) Get(ctx context.Context, merchantID, id string) (*domain.Payment, error) {
	return s.payments.GetForMerchant(ctx, merchantID, id)
}

func (s *PaymentService) List(ctx context.Context, f domain.PaymentFilter) ([]domain.Payment, error) {
	return s.payments.List(ctx, f)
}

func (s *PaymentService) Cancel(ctx context.Context, merchantID, id string) (*domain.Payment, error) {
	return s.payments.Cancel(ctx, merchantID, id)
}

func (s *PaymentService) Transactions(ctx context.Context, merchantID, paymentID string) ([]domain.ChainTransaction, error) {
	p, err := s.payments.GetForMerchant(ctx, merchantID, paymentID)
	if err != nil {
		return nil, err
	}
	return s.txs.ListByPayment(ctx, p.ID)
}

func (s *PaymentService) ListAssets(ctx context.Context) ([]domain.Asset, error) {
	return s.assets.ListEnabled(ctx)
}

func (s *PaymentService) ApplyTransfers(ctx context.Context, p domain.Payment, transfers []domain.ObservedTransfer) error {
	if !p.IsWatchable() || len(transfers) == 0 {
		return nil
	}
	bestConf := p.Confirmations
	var latestHash string
	now := time.Now().UTC()

	for _, t := range transfers {
		if !strings.EqualFold(t.ToAddress, p.Address) {
			continue
		}
		if !strings.EqualFold(t.AssetCode, p.AssetCode) {
			continue
		}
		ct := &domain.ChainTransaction{
			PaymentID:     p.ID,
			TxHash:        t.TxHash,
			FromAddress:   t.FromAddress,
			Amount:        t.Amount,
			Confirmations: t.Confirmations,
			BlockHeight:   int64Ptr(t.BlockHeight),
			BlockHash:     t.BlockHash,
			Status:        domain.TxDetected,
		}
		if t.Confirmations >= p.RequiredConfirmations {
			ct.Status = domain.TxConfirmed
		} else if t.Confirmations > 0 {
			ct.Status = domain.TxConfirming
		}
		if err := s.txs.Upsert(ctx, ct); err != nil {
			return err
		}
		if t.Confirmations > bestConf {
			bestConf = t.Confirmations
		}
		latestHash = t.TxHash
	}

	// Re-sum from persisted txs to avoid double-counting on re-scans.
	stored, err := s.txs.ListByPayment(ctx, p.ID)
	if err != nil {
		return err
	}
	sum := decimal.Zero
	bestConf = 0
	for _, t := range stored {
		if t.Status == domain.TxReorged {
			continue
		}
		sum = sum.Add(t.Amount)
		if t.Confirmations > bestConf {
			bestConf = t.Confirmations
		}
		latestHash = t.TxHash
	}
	if sum.IsZero() {
		return nil
	}

	prev := p.Status
	p.ReceivedAmount = sum
	p.Confirmations = bestConf
	p.TxHash = latestHash
	if p.DetectedAt == nil {
		p.DetectedAt = &now
	}

	match := money.Match(p.Amount, sum, s.tolerance)
	switch match {
	case "under":
		p.Status = domain.PaymentUnderpaid
	case "over":
		if bestConf >= p.RequiredConfirmations {
			p.Status = domain.PaymentOverpaid
			p.ConfirmedAt = &now
		} else if bestConf > 0 {
			p.Status = domain.PaymentConfirming
		} else {
			p.Status = domain.PaymentDetected
		}
	default:
		if bestConf >= p.RequiredConfirmations {
			p.Status = domain.PaymentConfirmed
			p.ConfirmedAt = &now
		} else if bestConf > 0 {
			p.Status = domain.PaymentConfirming
		} else {
			p.Status = domain.PaymentDetected
		}
	}

	if err := s.payments.ApplyObservation(ctx, &p); err != nil {
		return err
	}
	if p.Status != prev {
		_ = s.webhooks.EnqueuePayment(ctx, p)
	}
	return nil
}

func (s *PaymentService) RefreshConfirmations(ctx context.Context, p domain.Payment, conf int, height *int64, blockHash string) error {
	if p.TxHash == "" {
		return nil
	}
	stored, err := s.txs.GetByHash(ctx, p.ID, p.TxHash)
	if err == nil {
		stored.Confirmations = conf
		stored.BlockHeight = height
		stored.BlockHash = blockHash
		if conf >= p.RequiredConfirmations {
			stored.Status = domain.TxConfirmed
		} else if conf > 0 {
			stored.Status = domain.TxConfirming
		}
		_ = s.txs.Upsert(ctx, stored)
	}
	prev := p.Status
	p.Confirmations = conf
	now := time.Now().UTC()
	match := money.Match(p.Amount, p.ReceivedAmount, s.tolerance)
	if conf >= p.RequiredConfirmations {
		switch match {
		case "under":
			p.Status = domain.PaymentUnderpaid
		case "over":
			p.Status = domain.PaymentOverpaid
			p.ConfirmedAt = &now
		default:
			p.Status = domain.PaymentConfirmed
			p.ConfirmedAt = &now
		}
	} else if conf > 0 && p.Status != domain.PaymentUnderpaid {
		p.Status = domain.PaymentConfirming
	}
	if err := s.payments.ApplyObservation(ctx, &p); err != nil {
		return err
	}
	if p.Status != prev {
		_ = s.webhooks.EnqueuePayment(ctx, p)
	}
	return nil
}

func (s *PaymentService) ExpireDue(ctx context.Context) error {
	expired, err := s.payments.ExpireDue(ctx)
	if err != nil {
		return err
	}
	for _, p := range expired {
		_ = s.webhooks.EnqueuePayment(ctx, p)
	}
	return nil
}

func (s *PaymentService) Watchable(ctx context.Context) ([]domain.Payment, error) {
	return s.payments.ListWatchable(ctx)
}

func (s *PaymentService) Confirming(ctx context.Context) ([]domain.Payment, error) {
	return s.payments.ListConfirming(ctx)
}

func int64Ptr(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

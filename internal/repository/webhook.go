package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

type WebhookRepo struct {
	pool *pgxpool.Pool
}

func NewWebhookRepo(pool *pgxpool.Pool) *WebhookRepo {
	return &WebhookRepo{pool: pool}
}

func (r *WebhookRepo) Enqueue(ctx context.Context, d *domain.WebhookDelivery) error {
	payload, _ := json.Marshal(d.Payload)
	const q = `
		INSERT INTO webhook_deliveries (merchant_id, payment_id, event, payload, url, status, next_retry_at)
		VALUES ($1,$2,$3,$4,$5,'pending', now())
		RETURNING id, created_at`
	return r.pool.QueryRow(ctx, q, d.MerchantID, d.PaymentID, d.Event, payload, d.URL).Scan(&d.ID, &d.CreatedAt)
}

func (r *WebhookRepo) Due(ctx context.Context, limit int) ([]domain.WebhookDelivery, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, merchant_id, payment_id, event, payload, url, status, attempts, next_retry_at, COALESCE(last_error,''), COALESCE(last_status,0), delivered_at, created_at
		FROM webhook_deliveries
		WHERE status='pending' AND next_retry_at <= now()
		ORDER BY next_retry_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WebhookDelivery
	for rows.Next() {
		var d domain.WebhookDelivery
		var payload []byte
		if err := rows.Scan(&d.ID, &d.MerchantID, &d.PaymentID, &d.Event, &payload, &d.URL, &d.Status, &d.Attempts, &d.NextRetryAt, &d.LastError, &d.LastStatus, &d.DeliveredAt, &d.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(payload, &d.Payload)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *WebhookRepo) MarkDelivered(ctx context.Context, id string, statusCode int) error {
	_, err := r.pool.Exec(ctx, `UPDATE webhook_deliveries SET status='delivered', last_status=$2, delivered_at=now(), last_error='' WHERE id=$1`, id, statusCode)
	return err
}

func (r *WebhookRepo) MarkRetry(ctx context.Context, id string, attempts, statusCode int, errMsg string, next time.Time, failed bool) error {
	st := domain.WebhookPending
	if failed {
		st = domain.WebhookFailed
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE webhook_deliveries
		SET attempts=$2, last_status=$3, last_error=$4, next_retry_at=$5, status=$6
		WHERE id=$1`, id, attempts, statusCode, errMsg, next, st)
	return err
}

func (r *WebhookRepo) ListByPayment(ctx context.Context, paymentID string) ([]domain.WebhookDelivery, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, merchant_id, payment_id, event, payload, url, status, attempts, next_retry_at, COALESCE(last_error,''), COALESCE(last_status,0), delivered_at, created_at
		FROM webhook_deliveries WHERE payment_id=$1 ORDER BY created_at`, paymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WebhookDelivery
	for rows.Next() {
		var d domain.WebhookDelivery
		var payload []byte
		if err := rows.Scan(&d.ID, &d.MerchantID, &d.PaymentID, &d.Event, &payload, &d.URL, &d.Status, &d.Attempts, &d.NextRetryAt, &d.LastError, &d.LastStatus, &d.DeliveredAt, &d.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(payload, &d.Payload)
		out = append(out, d)
	}
	return out, rows.Err()
}

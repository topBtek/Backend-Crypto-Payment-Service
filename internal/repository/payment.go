package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

type PaymentRepo struct {
	pool *pgxpool.Pool
}

func NewPaymentRepo(pool *pgxpool.Pool) *PaymentRepo {
	return &PaymentRepo{pool: pool}
}

func (r *PaymentRepo) Create(ctx context.Context, p *domain.Payment) error {
	meta, _ := json.Marshal(p.Metadata)
	if p.Metadata == nil {
		meta = []byte(`{}`)
	}
	ext := nullStr(p.ExternalID)
	idem := nullStr(p.IdempotencyKey)
	const q = `
		INSERT INTO payments (
			merchant_id, external_id, asset_code, network, amount, received_amount,
			address, address_index, status, required_confirmations, confirmations,
			tx_hash, metadata, idempotency_key, expires_at
		) VALUES ($1,$2,$3,$4,$5,0,$6,$7,$8,$9,0,NULL,$10,$11,$12)
		RETURNING id, created_at, updated_at`
	err := r.pool.QueryRow(ctx, q,
		p.MerchantID, ext, p.AssetCode, p.Network, p.Amount,
		p.Address, p.AddressIndex, p.Status, p.RequiredConfirmations,
		meta, idem, p.ExpiresAt,
	).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt)
	if isUnique(err) {
		return domain.ErrConflict
	}
	return err
}

func (r *PaymentRepo) GetByIdempotency(ctx context.Context, merchantID, key string) (*domain.Payment, error) {
	return r.get(ctx, `SELECT `+paymentCols+` FROM payments WHERE merchant_id=$1 AND idempotency_key=$2`, merchantID, key)
}

func (r *PaymentRepo) Get(ctx context.Context, id string) (*domain.Payment, error) {
	return r.get(ctx, `SELECT `+paymentCols+` FROM payments WHERE id=$1`, id)
}

func (r *PaymentRepo) GetForMerchant(ctx context.Context, merchantID, id string) (*domain.Payment, error) {
	return r.get(ctx, `SELECT `+paymentCols+` FROM payments WHERE id=$1 AND merchant_id=$2`, id, merchantID)
}

func (r *PaymentRepo) List(ctx context.Context, f domain.PaymentFilter) ([]domain.Payment, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	q := `SELECT ` + paymentCols + ` FROM payments WHERE merchant_id=$1`
	args := []any{f.MerchantID}
	n := 2
	if f.Status != "" {
		q += ` AND status=$` + itoa(n)
		args = append(args, f.Status)
		n++
	}
	if f.ExternalID != "" {
		q += ` AND external_id=$` + itoa(n)
		args = append(args, f.ExternalID)
		n++
	}
	q += ` ORDER BY created_at DESC LIMIT $` + itoa(n) + ` OFFSET $` + itoa(n+1)
	args = append(args, limit, f.Offset)
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *PaymentRepo) ListWatchable(ctx context.Context) ([]domain.Payment, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+paymentCols+` FROM payments WHERE status IN ('pending','detected','confirming','underpaid') AND expires_at > now()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *PaymentRepo) ListConfirming(ctx context.Context) ([]domain.Payment, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+paymentCols+` FROM payments WHERE status IN ('detected','confirming','underpaid') AND tx_hash IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *PaymentRepo) ExpireDue(ctx context.Context) ([]domain.Payment, error) {
	rows, err := r.pool.Query(ctx, `
		UPDATE payments SET status='expired', updated_at=now()
		WHERE status='pending' AND expires_at <= now()
		RETURNING `+paymentCols)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *PaymentRepo) Cancel(ctx context.Context, merchantID, id string) (*domain.Payment, error) {
	row := r.pool.QueryRow(ctx, `
		UPDATE payments SET status='cancelled', updated_at=now()
		WHERE id=$1 AND merchant_id=$2 AND status='pending'
		RETURNING `+paymentCols, id, merchantID)
	p, err := scanPayment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPaymentImmutable
	}
	return p, err
}

func (r *PaymentRepo) ApplyObservation(ctx context.Context, p *domain.Payment) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE payments SET
			received_amount=$2, status=$3, confirmations=$4, tx_hash=$5,
			detected_at=COALESCE(detected_at, now()),
			confirmed_at=$6, updated_at=now()
		WHERE id=$1`,
		p.ID, p.ReceivedAmount, p.Status, p.Confirmations, nullStr(p.TxHash), p.ConfirmedAt,
	)
	return err
}

func (r *PaymentRepo) get(ctx context.Context, q string, args ...any) (*domain.Payment, error) {
	p, err := scanPayment(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return p, err
}

const paymentCols = `id, merchant_id, COALESCE(external_id,''), asset_code, network, amount, received_amount,
	address, address_index, status, required_confirmations, confirmations, COALESCE(tx_hash,''),
	metadata, COALESCE(idempotency_key,''), expires_at, detected_at, confirmed_at, created_at, updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanPayment(s scanner) (*domain.Payment, error) {
	var p domain.Payment
	var meta []byte
	if err := s.Scan(
		&p.ID, &p.MerchantID, &p.ExternalID, &p.AssetCode, &p.Network, &p.Amount, &p.ReceivedAmount,
		&p.Address, &p.AddressIndex, &p.Status, &p.RequiredConfirmations, &p.Confirmations, &p.TxHash,
		&meta, &p.IdempotencyKey, &p.ExpiresAt, &p.DetectedAt, &p.ConfirmedAt, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if len(meta) > 0 {
		_ = json.Unmarshal(meta, &p.Metadata)
	}
	return &p, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

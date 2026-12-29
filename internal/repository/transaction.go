package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

type TxRepo struct {
	pool *pgxpool.Pool
}

func NewTxRepo(pool *pgxpool.Pool) *TxRepo {
	return &TxRepo{pool: pool}
}

func (r *TxRepo) Upsert(ctx context.Context, t *domain.ChainTransaction) error {
	const q = `
		INSERT INTO chain_transactions (payment_id, tx_hash, from_address, amount, confirmations, block_height, block_hash, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (payment_id, tx_hash) DO UPDATE SET
			amount = EXCLUDED.amount,
			from_address = EXCLUDED.from_address,
			confirmations = EXCLUDED.confirmations,
			block_height = EXCLUDED.block_height,
			block_hash = EXCLUDED.block_hash,
			status = EXCLUDED.status,
			confirmed_at = CASE WHEN EXCLUDED.status = 'confirmed' THEN COALESCE(chain_transactions.confirmed_at, now()) ELSE chain_transactions.confirmed_at END
		RETURNING id, observed_at, confirmed_at`
	return r.pool.QueryRow(ctx, q,
		t.PaymentID, t.TxHash, nullStr(t.FromAddress), t.Amount, t.Confirmations, t.BlockHeight, nullStr(t.BlockHash), t.Status,
	).Scan(&t.ID, &t.ObservedAt, &t.ConfirmedAt)
}

func (r *TxRepo) ListByPayment(ctx context.Context, paymentID string) ([]domain.ChainTransaction, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, payment_id, tx_hash, COALESCE(from_address,''), amount, confirmations, block_height, COALESCE(block_hash,''), status, observed_at, confirmed_at
		FROM chain_transactions WHERE payment_id=$1 ORDER BY observed_at`, paymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ChainTransaction
	for rows.Next() {
		var t domain.ChainTransaction
		if err := rows.Scan(&t.ID, &t.PaymentID, &t.TxHash, &t.FromAddress, &t.Amount, &t.Confirmations, &t.BlockHeight, &t.BlockHash, &t.Status, &t.ObservedAt, &t.ConfirmedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *TxRepo) GetByHash(ctx context.Context, paymentID, hash string) (*domain.ChainTransaction, error) {
	var t domain.ChainTransaction
	err := r.pool.QueryRow(ctx, `
		SELECT id, payment_id, tx_hash, COALESCE(from_address,''), amount, confirmations, block_height, COALESCE(block_hash,''), status, observed_at, confirmed_at
		FROM chain_transactions WHERE payment_id=$1 AND tx_hash=$2`, paymentID, hash).
		Scan(&t.ID, &t.PaymentID, &t.TxHash, &t.FromAddress, &t.Amount, &t.Confirmations, &t.BlockHeight, &t.BlockHash, &t.Status, &t.ObservedAt, &t.ConfirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &t, err
}

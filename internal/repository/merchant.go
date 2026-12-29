package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

type MerchantRepo struct {
	pool *pgxpool.Pool
}

func NewMerchantRepo(pool *pgxpool.Pool) *MerchantRepo {
	return &MerchantRepo{pool: pool}
}

func (r *MerchantRepo) Create(ctx context.Context, m *domain.Merchant) error {
	const q = `
		INSERT INTO merchants (name, email, webhook_url, webhook_secret, status)
		VALUES ($1,$2,$3,$4,$5)
		RETURNING id, created_at, updated_at`
	err := r.pool.QueryRow(ctx, q, m.Name, m.Email, nullStr(m.WebhookURL), m.WebhookSecret, m.Status).
		Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
	if isUnique(err) {
		return domain.ErrConflict
	}
	return err
}

func (r *MerchantRepo) Get(ctx context.Context, id string) (*domain.Merchant, error) {
	return r.scan(ctx, `SELECT id,name,email,COALESCE(webhook_url,''),webhook_secret,status,created_at,updated_at FROM merchants WHERE id=$1`, id)
}

func (r *MerchantRepo) GetByEmail(ctx context.Context, email string) (*domain.Merchant, error) {
	return r.scan(ctx, `SELECT id,name,email,COALESCE(webhook_url,''),webhook_secret,status,created_at,updated_at FROM merchants WHERE email=$1`, email)
}

func (r *MerchantRepo) UpdateWebhook(ctx context.Context, id, url, secret string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE merchants SET webhook_url=$2, webhook_secret=COALESCE(NULLIF($3,''), webhook_secret), updated_at=now() WHERE id=$1`, id, nullStr(url), secret)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *MerchantRepo) SetStatus(ctx context.Context, id string, status domain.MerchantStatus) error {
	tag, err := r.pool.Exec(ctx, `UPDATE merchants SET status=$2, updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *MerchantRepo) CreateAPIKey(ctx context.Context, k *domain.APIKey) error {
	const q = `
		INSERT INTO api_keys (merchant_id, name, key_prefix, key_hash)
		VALUES ($1,$2,$3,$4)
		RETURNING id, created_at`
	return r.pool.QueryRow(ctx, q, k.MerchantID, k.Name, k.KeyPrefix, k.KeyHash).Scan(&k.ID, &k.CreatedAt)
}

func (r *MerchantRepo) FindAPIKeyByHash(ctx context.Context, hash string) (*domain.APIKey, *domain.Merchant, error) {
	const q = `
		SELECT k.id, k.merchant_id, k.name, k.key_prefix, k.key_hash, k.last_used_at, k.revoked_at, k.created_at,
		       m.id, m.name, m.email, COALESCE(m.webhook_url,''), m.webhook_secret, m.status, m.created_at, m.updated_at
		FROM api_keys k
		JOIN merchants m ON m.id = k.merchant_id
		WHERE k.key_hash = $1`
	var k domain.APIKey
	var m domain.Merchant
	err := r.pool.QueryRow(ctx, q, hash).Scan(
		&k.ID, &k.MerchantID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.LastUsedAt, &k.RevokedAt, &k.CreatedAt,
		&m.ID, &m.Name, &m.Email, &m.WebhookURL, &m.WebhookSecret, &m.Status, &m.CreatedAt, &m.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, domain.ErrUnauthorized
	}
	if err != nil {
		return nil, nil, err
	}
	if k.RevokedAt != nil {
		return nil, nil, domain.ErrUnauthorized
	}
	return &k, &m, nil
}

func (r *MerchantRepo) TouchAPIKey(ctx context.Context, id string) {
	_, _ = r.pool.Exec(ctx, `UPDATE api_keys SET last_used_at=now() WHERE id=$1`, id)
}

func (r *MerchantRepo) ListAPIKeys(ctx context.Context, merchantID string) ([]domain.APIKey, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, merchant_id, name, key_prefix, key_hash, last_used_at, revoked_at, created_at FROM api_keys WHERE merchant_id=$1 ORDER BY created_at DESC`, merchantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.APIKey
	for rows.Next() {
		var k domain.APIKey
		if err := rows.Scan(&k.ID, &k.MerchantID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.LastUsedAt, &k.RevokedAt, &k.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (r *MerchantRepo) RevokeAPIKey(ctx context.Context, merchantID, keyID string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE api_keys SET revoked_at=now() WHERE id=$1 AND merchant_id=$2 AND revoked_at IS NULL`, keyID, merchantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *MerchantRepo) NextAddressIndex(ctx context.Context, merchantID, network string) (int64, error) {
	const q = `
		INSERT INTO wallet_cursors (merchant_id, network, next_index, updated_at)
		VALUES ($1,$2,1,now())
		ON CONFLICT (merchant_id, network)
		DO UPDATE SET next_index = wallet_cursors.next_index + 1, updated_at = now()
		RETURNING next_index - 1`
	var idx int64
	err := r.pool.QueryRow(ctx, q, merchantID, network).Scan(&idx)
	return idx, err
}

func (r *MerchantRepo) scan(ctx context.Context, q string, arg any) (*domain.Merchant, error) {
	var m domain.Merchant
	err := r.pool.QueryRow(ctx, q, arg).Scan(&m.ID, &m.Name, &m.Email, &m.WebhookURL, &m.WebhookSecret, &m.Status, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &m, err
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func isUnique(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}

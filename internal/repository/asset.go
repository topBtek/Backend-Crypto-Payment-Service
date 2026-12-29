package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

type AssetRepo struct {
	pool *pgxpool.Pool
}

func NewAssetRepo(pool *pgxpool.Pool) *AssetRepo {
	return &AssetRepo{pool: pool}
}

func (r *AssetRepo) ListEnabled(ctx context.Context) ([]domain.Asset, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT code, network, display_name, decimals, min_confirmations, native, COALESCE(contract_address,''), enabled
		FROM assets WHERE enabled = true ORDER BY network, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Asset
	for rows.Next() {
		var a domain.Asset
		if err := rows.Scan(&a.Code, &a.Network, &a.DisplayName, &a.Decimals, &a.MinConfirmations, &a.Native, &a.ContractAddress, &a.Enabled); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *AssetRepo) Get(ctx context.Context, code, network string) (*domain.Asset, error) {
	var a domain.Asset
	err := r.pool.QueryRow(ctx, `
		SELECT code, network, display_name, decimals, min_confirmations, native, COALESCE(contract_address,''), enabled
		FROM assets WHERE code=$1 AND network=$2`, code, network).
		Scan(&a.Code, &a.Network, &a.DisplayName, &a.Decimals, &a.MinConfirmations, &a.Native, &a.ContractAddress, &a.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrUnsupportedAsset
	}
	if err != nil {
		return nil, err
	}
	if !a.Enabled {
		return nil, domain.ErrUnsupportedAsset
	}
	return &a, nil
}

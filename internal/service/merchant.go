package service

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"github.com/topbtek/crypto-payment-service/internal/domain"
	"github.com/topbtek/crypto-payment-service/internal/repository"
	pkgcrypto "github.com/topbtek/crypto-payment-service/pkg/crypto"
)

type MerchantService struct {
	repo *repository.MerchantRepo
	env  string
}

func NewMerchantService(repo *repository.MerchantRepo, env string) *MerchantService {
	return &MerchantService{repo: repo, env: env}
}

type RegisterInput struct {
	Name       string
	Email      string
	WebhookURL string
}

func (s *MerchantService) Register(ctx context.Context, in RegisterInput) (*domain.Merchant, *domain.APIKey, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Name == "" || in.Email == "" {
		return nil, nil, fmt.Errorf("%w: name and email are required", domain.ErrInvalidInput)
	}
	if _, err := mail.ParseAddress(in.Email); err != nil {
		return nil, nil, fmt.Errorf("%w: invalid email", domain.ErrInvalidInput)
	}
	secret, err := pkgcrypto.RandomHex(32)
	if err != nil {
		return nil, nil, err
	}
	m := &domain.Merchant{
		Name:          in.Name,
		Email:         in.Email,
		WebhookURL:    strings.TrimSpace(in.WebhookURL),
		WebhookSecret: secret,
		Status:        domain.MerchantActive,
	}
	if err := s.repo.Create(ctx, m); err != nil {
		return nil, nil, err
	}
	key, err := s.issueKey(ctx, m.ID, "default")
	if err != nil {
		return nil, nil, err
	}
	return m, key, nil
}

func (s *MerchantService) Get(ctx context.Context, id string) (*domain.Merchant, error) {
	return s.repo.Get(ctx, id)
}

func (s *MerchantService) UpdateWebhook(ctx context.Context, id, url, secret string) error {
	return s.repo.UpdateWebhook(ctx, id, strings.TrimSpace(url), strings.TrimSpace(secret))
}

func (s *MerchantService) CreateAPIKey(ctx context.Context, merchantID, name string) (*domain.APIKey, error) {
	if strings.TrimSpace(name) == "" {
		name = "key"
	}
	return s.issueKey(ctx, merchantID, name)
}

func (s *MerchantService) ListAPIKeys(ctx context.Context, merchantID string) ([]domain.APIKey, error) {
	return s.repo.ListAPIKeys(ctx, merchantID)
}

func (s *MerchantService) RevokeAPIKey(ctx context.Context, merchantID, keyID string) error {
	return s.repo.RevokeAPIKey(ctx, merchantID, keyID)
}

func (s *MerchantService) Authenticate(ctx context.Context, plaintext string) (*domain.Merchant, *domain.APIKey, error) {
	if plaintext == "" {
		return nil, nil, domain.ErrUnauthorized
	}
	hash := pkgcrypto.HashAPIKey(plaintext)
	key, merchant, err := s.repo.FindAPIKeyByHash(ctx, hash)
	if err != nil {
		return nil, nil, err
	}
	if !merchant.IsActive() {
		return nil, nil, domain.ErrMerchantSuspended
	}
	s.repo.TouchAPIKey(ctx, key.ID)
	return merchant, key, nil
}

func (s *MerchantService) issueKey(ctx context.Context, merchantID, name string) (*domain.APIKey, error) {
	env := "live"
	if s.env == "development" || s.env == "test" {
		env = "test"
	}
	plain, prefix, err := pkgcrypto.NewAPIKey(env)
	if err != nil {
		return nil, err
	}
	k := &domain.APIKey{
		MerchantID: merchantID,
		Name:       name,
		KeyPrefix:  prefix,
		KeyHash:    pkgcrypto.HashAPIKey(plain),
		Plaintext:  plain,
	}
	if err := s.repo.CreateAPIKey(ctx, k); err != nil {
		return nil, err
	}
	return k, nil
}

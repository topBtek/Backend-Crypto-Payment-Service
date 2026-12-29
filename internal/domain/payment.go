package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type PaymentStatus string

const (
	PaymentPending    PaymentStatus = "pending"
	PaymentDetected   PaymentStatus = "detected"
	PaymentConfirming PaymentStatus = "confirming"
	PaymentConfirmed  PaymentStatus = "confirmed"
	PaymentUnderpaid  PaymentStatus = "underpaid"
	PaymentOverpaid   PaymentStatus = "overpaid"
	PaymentExpired    PaymentStatus = "expired"
	PaymentCancelled  PaymentStatus = "cancelled"
)

type Payment struct {
	ID                     string          `json:"id"`
	MerchantID             string          `json:"merchant_id"`
	ExternalID             string          `json:"external_id,omitempty"`
	AssetCode              string          `json:"asset"`
	Network                string          `json:"network"`
	Amount                 decimal.Decimal `json:"amount"`
	ReceivedAmount         decimal.Decimal `json:"received_amount"`
	Address                string          `json:"address"`
	AddressIndex           int64           `json:"-"`
	Status                 PaymentStatus   `json:"status"`
	RequiredConfirmations  int             `json:"required_confirmations"`
	Confirmations          int             `json:"confirmations"`
	TxHash                 string          `json:"tx_hash,omitempty"`
	Metadata               map[string]any  `json:"metadata,omitempty"`
	IdempotencyKey         string          `json:"-"`
	ExpiresAt              time.Time       `json:"expires_at"`
	DetectedAt             *time.Time      `json:"detected_at,omitempty"`
	ConfirmedAt            *time.Time      `json:"confirmed_at,omitempty"`
	CreatedAt              time.Time       `json:"created_at"`
	UpdatedAt              time.Time       `json:"updated_at"`
}

func (p Payment) IsWatchable() bool {
	switch p.Status {
	case PaymentPending, PaymentDetected, PaymentConfirming, PaymentUnderpaid:
		return true
	default:
		return false
	}
}

func (p Payment) IsTerminal() bool {
	switch p.Status {
	case PaymentConfirmed, PaymentOverpaid, PaymentExpired, PaymentCancelled:
		return true
	default:
		return false
	}
}

func (p Payment) CanCancel() bool {
	return p.Status == PaymentPending
}

type CreatePayment struct {
	MerchantID     string
	ExternalID     string
	AssetCode      string
	Network        string
	Amount         decimal.Decimal
	TTL            time.Duration
	Metadata       map[string]any
	IdempotencyKey string
}

type PaymentFilter struct {
	MerchantID string
	Status     PaymentStatus
	ExternalID string
	Limit      int
	Offset     int
}

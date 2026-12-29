package domain

import (
	"time"
)

type WebhookStatus string

const (
	WebhookPending   WebhookStatus = "pending"
	WebhookDelivered WebhookStatus = "delivered"
	WebhookFailed    WebhookStatus = "failed"
)

type WebhookEvent string

const (
	EventPaymentDetected   WebhookEvent = "payment.detected"
	EventPaymentConfirming WebhookEvent = "payment.confirming"
	EventPaymentConfirmed  WebhookEvent = "payment.confirmed"
	EventPaymentUnderpaid  WebhookEvent = "payment.underpaid"
	EventPaymentOverpaid   WebhookEvent = "payment.overpaid"
	EventPaymentExpired    WebhookEvent = "payment.expired"
)

type WebhookDelivery struct {
	ID           string         `json:"id"`
	MerchantID   string         `json:"merchant_id"`
	PaymentID    string         `json:"payment_id"`
	Event        WebhookEvent   `json:"event"`
	Payload      map[string]any `json:"payload"`
	URL          string         `json:"url"`
	Status       WebhookStatus  `json:"status"`
	Attempts     int            `json:"attempts"`
	NextRetryAt  time.Time      `json:"next_retry_at"`
	LastError    string         `json:"last_error,omitempty"`
	LastStatus   int            `json:"last_status,omitempty"`
	DeliveredAt  *time.Time     `json:"delivered_at,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
}

func EventForStatus(s PaymentStatus) (WebhookEvent, bool) {
	switch s {
	case PaymentDetected:
		return EventPaymentDetected, true
	case PaymentConfirming:
		return EventPaymentConfirming, true
	case PaymentConfirmed:
		return EventPaymentConfirmed, true
	case PaymentUnderpaid:
		return EventPaymentUnderpaid, true
	case PaymentOverpaid:
		return EventPaymentOverpaid, true
	case PaymentExpired:
		return EventPaymentExpired, true
	default:
		return "", false
	}
}

func Backoff(attempt int) time.Duration {
	// 30s, 1m, 2m, 4m, 8m, 16m, 32m, 64m
	d := 30 * time.Second
	for i := 1; i < attempt; i++ {
		d *= 2
		if d > 64*time.Minute {
			return 64 * time.Minute
		}
	}
	return d
}

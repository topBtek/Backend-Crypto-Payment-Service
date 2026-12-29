package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type TxStatus string

const (
	TxDetected   TxStatus = "detected"
	TxConfirming TxStatus = "confirming"
	TxConfirmed  TxStatus = "confirmed"
	TxReorged    TxStatus = "reorged"
)

type ChainTransaction struct {
	ID            string          `json:"id"`
	PaymentID     string          `json:"payment_id"`
	TxHash        string          `json:"tx_hash"`
	FromAddress   string          `json:"from_address,omitempty"`
	Amount        decimal.Decimal `json:"amount"`
	Confirmations int             `json:"confirmations"`
	BlockHeight   *int64          `json:"block_height,omitempty"`
	BlockHash     string          `json:"block_hash,omitempty"`
	Status        TxStatus        `json:"status"`
	ObservedAt    time.Time       `json:"observed_at"`
	ConfirmedAt   *time.Time      `json:"confirmed_at,omitempty"`
}

// ObservedTransfer is what a chain client reports for an address.
type ObservedTransfer struct {
	TxHash      string
	FromAddress string
	ToAddress   string
	Amount      decimal.Decimal
	AssetCode   string
	Network     string
	BlockHeight int64
	BlockHash   string
	Confirmations int
	Contract    string
}

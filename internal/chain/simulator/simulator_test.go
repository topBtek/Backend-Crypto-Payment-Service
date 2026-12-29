package simulator

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

func TestCreditAndConfirmations(t *testing.T) {
	s := New()
	s.Credit("ethereum", "0xabc", "ETH", "0xfrom", "tx1", decimal.RequireFromString("1.5"), 0)
	asset := domain.Asset{Code: "ETH", Network: "ethereum", Decimals: 18, Native: true}
	got, err := s.TransfersTo(context.Background(), "0xabc", asset)
	if err != nil || len(got) != 1 {
		t.Fatalf("transfers: %v %v", got, err)
	}
	if !got[0].Amount.Equal(decimal.RequireFromString("1.5")) {
		t.Fatalf("amount %s", got[0].Amount)
	}
	s.Tick()
	s.Tick()
	conf, _, _, err := s.TxConfirmations(context.Background(), "tx1")
	if err != nil || conf < 1 {
		t.Fatalf("confirmations %d %v", conf, err)
	}
}

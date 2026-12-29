package chain

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

// Client talks to a single blockchain (or a family, e.g. EVM).
type Client interface {
	Network() string
	Head(ctx context.Context) (height int64, hash string, err error)
	TransfersTo(ctx context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error)
	TxConfirmations(ctx context.Context, txHash string) (int, *int64, string, error)
}

type Registry struct {
	clients map[string]Client
}

func NewRegistry(clients ...Client) *Registry {
	r := &Registry{clients: map[string]Client{}}
	for _, c := range clients {
		if c != nil {
			r.clients[strings.ToLower(c.Network())] = c
		}
	}
	return r
}

func (r *Registry) For(network string) (Client, bool) {
	c, ok := r.clients[strings.ToLower(network)]
	return c, ok
}

func ToAtomic(amount decimal.Decimal, decimals int) decimal.Decimal {
	return amount.Shift(int32(decimals)).Truncate(0)
}

func FromAtomic(atomic decimal.Decimal, decimals int) decimal.Decimal {
	return atomic.Shift(-int32(decimals))
}

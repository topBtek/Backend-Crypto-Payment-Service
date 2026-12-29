package simulator

import (
	"context"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

// Simulator is an in-process chain used when DEV_SIMULATOR=true.
// HTTP POST /v1/dev/simulate credits an address so the monitor can pick it up.
type Simulator struct {
	mu      sync.RWMutex
	height  int64
	credits map[string][]domain.ObservedTransfer // key: network|address|asset
}

func New() *Simulator {
	return &Simulator{
		height:  1_000_000,
		credits: map[string][]domain.ObservedTransfer{},
	}
}

func (s *Simulator) Network() string { return "simulator" }

func (s *Simulator) Tick() {
	s.mu.Lock()
	s.height++
	s.mu.Unlock()
}

func (s *Simulator) Head(_ context.Context) (int64, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.height, "", nil
}

func key(network, addr, asset string) string {
	return network + "|" + addr + "|" + asset
}

func (s *Simulator) Credit(network, addr, asset, from, txHash string, amount decimal.Decimal, confirmations int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key(network, addr, asset)
	if txHash == "" {
		txHash = "sim-" + time.Now().UTC().Format("20060102T150405.000000000")
	}
	s.credits[k] = append(s.credits[k], domain.ObservedTransfer{
		TxHash:        txHash,
		FromAddress:   from,
		ToAddress:     addr,
		Amount:        amount,
		AssetCode:     asset,
		Network:       network,
		BlockHeight:   s.height,
		Confirmations: confirmations,
	})
}

func (s *Simulator) TransfersTo(_ context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := append([]domain.ObservedTransfer(nil), s.credits[key(asset.Network, addr, asset.Code)]...)
	for i := range cp {
		conf := int(s.height - cp[i].BlockHeight + 1)
		if cp[i].Confirmations > conf {
			conf = cp[i].Confirmations
		}
		cp[i].Confirmations = conf
	}
	return cp, nil
}

func (s *Simulator) TxConfirmations(_ context.Context, txHash string) (int, *int64, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, list := range s.credits {
		for _, t := range list {
			if t.TxHash == txHash {
				conf := int(s.height - t.BlockHeight + 1)
				if t.Confirmations > conf {
					conf = t.Confirmations
				}
				h := t.BlockHeight
				return conf, &h, "", nil
			}
		}
	}
	return 0, nil, "", nil
}

// Adapter wraps the simulator so it answers as a given network.
type Adapter struct {
	NetworkName string
	Sim         *Simulator
}

func (a *Adapter) Network() string { return a.NetworkName }

func (a *Adapter) Head(ctx context.Context) (int64, string, error) {
	return a.Sim.Head(ctx)
}

func (a *Adapter) TransfersTo(ctx context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error) {
	return a.Sim.TransfersTo(ctx, addr, asset)
}

func (a *Adapter) TxConfirmations(ctx context.Context, txHash string) (int, *int64, string, error) {
	return a.Sim.TxConfirmations(ctx, txHash)
}

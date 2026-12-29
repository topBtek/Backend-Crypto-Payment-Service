package worker

import (
	"context"
	"time"

	"github.com/topbtek/crypto-payment-service/internal/chain"
	"github.com/topbtek/crypto-payment-service/internal/chain/simulator"
	"github.com/topbtek/crypto-payment-service/internal/repository"
	"github.com/topbtek/crypto-payment-service/internal/service"
	"go.uber.org/zap"
)

type Engine struct {
	payments *service.PaymentService
	webhooks *service.WebhookService
	assets   *repository.AssetRepo
	chains   *chain.Registry
	sim      *simulator.Simulator
	log      *zap.Logger

	monitorEvery time.Duration
	confirmEvery time.Duration
	expireEvery  time.Duration
	webhookEvery time.Duration
}

func New(
	payments *service.PaymentService,
	webhooks *service.WebhookService,
	assets *repository.AssetRepo,
	chains *chain.Registry,
	sim *simulator.Simulator,
	log *zap.Logger,
	monitor, confirm, expire, webhook time.Duration,
) *Engine {
	return &Engine{
		payments:     payments,
		webhooks:     webhooks,
		assets:       assets,
		chains:       chains,
		sim:          sim,
		log:          log,
		monitorEvery: monitor,
		confirmEvery: confirm,
		expireEvery:  expire,
		webhookEvery: webhook,
	}
}

func (e *Engine) Run(ctx context.Context) {
	go e.loop(ctx, e.monitorEvery, e.monitor)
	go e.loop(ctx, e.confirmEvery, e.confirm)
	go e.loop(ctx, e.expireEvery, e.expire)
	go e.loop(ctx, e.webhookEvery, e.webhooks.Drain)
}

func (e *Engine) loop(ctx context.Context, every time.Duration, fn func(context.Context) error) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if e.sim != nil {
				e.sim.Tick()
			}
			cctx, cancel := context.WithTimeout(ctx, every*3)
			if err := fn(cctx); err != nil {
				e.log.Warn("worker", zap.Error(err))
			}
			cancel()
		}
	}
}

func (e *Engine) monitor(ctx context.Context) error {
	payments, err := e.payments.Watchable(ctx)
	if err != nil {
		return err
	}
	for _, p := range payments {
		client, ok := e.chains.For(p.Network)
		if !ok {
			continue
		}
		asset, err := e.assets.Get(ctx, p.AssetCode, p.Network)
		if err != nil {
			continue
		}
		transfers, err := client.TransfersTo(ctx, p.Address, *asset)
		if err != nil {
			e.log.Warn("scan address", zap.String("payment", p.ID), zap.Error(err))
			continue
		}
		if err := e.payments.ApplyTransfers(ctx, p, transfers); err != nil {
			e.log.Warn("apply transfers", zap.String("payment", p.ID), zap.Error(err))
		}
	}
	return nil
}

func (e *Engine) confirm(ctx context.Context) error {
	payments, err := e.payments.Confirming(ctx)
	if err != nil {
		return err
	}
	for _, p := range payments {
		client, ok := e.chains.For(p.Network)
		if !ok || p.TxHash == "" {
			continue
		}
		conf, height, hash, err := client.TxConfirmations(ctx, p.TxHash)
		if err != nil {
			e.log.Warn("confirmations", zap.String("payment", p.ID), zap.Error(err))
			continue
		}
		if err := e.payments.RefreshConfirmations(ctx, p, conf, height, hash); err != nil {
			e.log.Warn("refresh confirmations", zap.String("payment", p.ID), zap.Error(err))
		}
	}
	return nil
}

func (e *Engine) expire(ctx context.Context) error {
	return e.payments.ExpireDue(ctx)
}

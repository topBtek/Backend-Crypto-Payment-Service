package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/topbtek/crypto-payment-service/internal/config"
	"github.com/topbtek/crypto-payment-service/internal/service"
	"go.uber.org/zap"
)

func NewRouter(cfg *config.Config, log *zap.Logger, h *Handlers, merchants *service.MerchantService, ready func() error) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(Recoverer(log))
	r.Use(Logger(log))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-API-Key", "X-Admin-Key", "Idempotency-Key"},
		ExposedHeaders:   []string{"X-Request-Id"},
		AllowCredentials: false,
		MaxAge:           300,
	}))
	r.Use(NewRateLimiter(cfg.RateLimitRPS).Middleware)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeData(w, http.StatusOK, map[string]any{"status": "ok", "service": cfg.AppName})
	})
	r.Get("/ready", func(w http.ResponseWriter, _ *http.Request) {
		if err := ready(); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, envelope{Error: err.Error()})
			return
		}
		writeData(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	r.Route("/v1", func(r chi.Router) {
		r.Post("/merchants", h.RegisterMerchant)
		r.Get("/assets", h.ListAssets)

		r.Group(func(r chi.Router) {
			r.Use(Auth(merchants))
			r.Get("/me", h.Me)
			r.Patch("/me/webhook", h.UpdateWebhook)
			r.Post("/api-keys", h.CreateAPIKey)
			r.Get("/api-keys", h.ListAPIKeys)
			r.Delete("/api-keys/{id}", h.RevokeAPIKey)

			r.Post("/payments", h.CreatePayment)
			r.Get("/payments", h.ListPayments)
			r.Get("/payments/{id}", h.GetPayment)
			r.Post("/payments/{id}/cancel", h.CancelPayment)
			r.Get("/payments/{id}/transactions", h.PaymentTransactions)
			r.Get("/payments/{id}/webhooks", h.PaymentWebhooks)

			if cfg.DevSimulator {
				r.Post("/dev/simulate", h.SimulateCredit)
			}
		})
	})

	return r
}

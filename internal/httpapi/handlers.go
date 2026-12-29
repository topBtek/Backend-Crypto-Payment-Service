package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
	"github.com/topbtek/crypto-payment-service/internal/chain/simulator"
	"github.com/topbtek/crypto-payment-service/internal/domain"
	"github.com/topbtek/crypto-payment-service/internal/service"
)

type Handlers struct {
	Merchants *service.MerchantService
	Payments  *service.PaymentService
	Webhooks  *service.WebhookService
	Sim       *simulator.Simulator
	DevMode   bool
}

type registerReq struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	WebhookURL string `json:"webhook_url"`
}

func (h *Handlers) RegisterMerchant(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	m, key, err := h.Merchants.Register(r.Context(), service.RegisterInput{
		Name: req.Name, Email: req.Email, WebhookURL: req.WebhookURL,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusCreated, map[string]any{
		"merchant":       m,
		"api_key":        key.Plaintext,
		"key":            key,
		"webhook_secret": m.WebhookSecret,
	})
}

func (h *Handlers) Me(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, MerchantFrom(r.Context()))
}

type webhookReq struct {
	URL    string `json:"url"`
	Secret string `json:"secret"`
}

func (h *Handlers) UpdateWebhook(w http.ResponseWriter, r *http.Request) {
	var req webhookReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	m := MerchantFrom(r.Context())
	if err := h.Merchants.UpdateWebhook(r.Context(), m.ID, req.URL, req.Secret); err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]string{"status": "updated"})
}

type createKeyReq struct {
	Name string `json:"name"`
}

func (h *Handlers) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req createKeyReq
	_ = decodeJSON(r, &req)
	m := MerchantFrom(r.Context())
	k, err := h.Merchants.CreateAPIKey(r.Context(), m.ID, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusCreated, k)
}

func (h *Handlers) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	m := MerchantFrom(r.Context())
	keys, err := h.Merchants.ListAPIKeys(r.Context(), m.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, keys)
}

func (h *Handlers) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	m := MerchantFrom(r.Context())
	if err := h.Merchants.RevokeAPIKey(r.Context(), m.ID, chi.URLParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (h *Handlers) ListAssets(w http.ResponseWriter, r *http.Request) {
	assets, err := h.Payments.ListAssets(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, assets)
}

type createPaymentReq struct {
	Asset      string         `json:"asset"`
	Network    string         `json:"network"`
	Amount     string         `json:"amount"`
	ExternalID string         `json:"external_id"`
	TTL        string         `json:"ttl"`
	Metadata   map[string]any `json:"metadata"`
}

func (h *Handlers) CreatePayment(w http.ResponseWriter, r *http.Request) {
	var req createPaymentReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	amt, err := decimal.NewFromString(req.Amount)
	if err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	var ttl time.Duration
	if req.TTL != "" {
		ttl, err = time.ParseDuration(req.TTL)
		if err != nil {
			writeError(w, domain.ErrInvalidInput)
			return
		}
	}
	m := MerchantFrom(r.Context())
	p, err := h.Payments.Create(r.Context(), domain.CreatePayment{
		MerchantID:     m.ID,
		ExternalID:     req.ExternalID,
		AssetCode:      req.Asset,
		Network:        req.Network,
		Amount:         amt,
		TTL:            ttl,
		Metadata:       req.Metadata,
		IdempotencyKey: r.Header.Get("Idempotency-Key"),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusCreated, p)
}

func (h *Handlers) GetPayment(w http.ResponseWriter, r *http.Request) {
	m := MerchantFrom(r.Context())
	p, err := h.Payments.Get(r.Context(), m.ID, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, p)
}

func (h *Handlers) ListPayments(w http.ResponseWriter, r *http.Request) {
	m := MerchantFrom(r.Context())
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	list, err := h.Payments.List(r.Context(), domain.PaymentFilter{
		MerchantID: m.ID,
		Status:     domain.PaymentStatus(q.Get("status")),
		ExternalID: q.Get("external_id"),
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, list)
}

func (h *Handlers) CancelPayment(w http.ResponseWriter, r *http.Request) {
	m := MerchantFrom(r.Context())
	p, err := h.Payments.Cancel(r.Context(), m.ID, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, p)
}

func (h *Handlers) PaymentTransactions(w http.ResponseWriter, r *http.Request) {
	m := MerchantFrom(r.Context())
	txs, err := h.Payments.Transactions(r.Context(), m.ID, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, txs)
}

func (h *Handlers) PaymentWebhooks(w http.ResponseWriter, r *http.Request) {
	m := MerchantFrom(r.Context())
	if _, err := h.Payments.Get(r.Context(), m.ID, chi.URLParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	list, err := h.Webhooks.List(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, list)
}

type simulateReq struct {
	PaymentID     string `json:"payment_id"`
	Amount        string `json:"amount"`
	From          string `json:"from"`
	TxHash        string `json:"tx_hash"`
	Confirmations int    `json:"confirmations"`
}

func (h *Handlers) SimulateCredit(w http.ResponseWriter, r *http.Request) {
	if !h.DevMode || h.Sim == nil {
		writeJSON(w, http.StatusNotFound, envelope{Error: "not found"})
		return
	}
	var req simulateReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	m := MerchantFrom(r.Context())
	p, err := h.Payments.Get(r.Context(), m.ID, req.PaymentID)
	if err != nil {
		writeError(w, err)
		return
	}
	amt := p.Amount
	if req.Amount != "" {
		amt, err = decimal.NewFromString(req.Amount)
		if err != nil {
			writeError(w, domain.ErrInvalidInput)
			return
		}
	}
	h.Sim.Credit(p.Network, p.Address, p.AssetCode, req.From, req.TxHash, amt, req.Confirmations)
	writeData(w, http.StatusAccepted, map[string]string{"status": "credited"})
}

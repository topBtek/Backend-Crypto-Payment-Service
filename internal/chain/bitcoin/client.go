package bitcoin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/topbtek/crypto-payment-service/internal/chain"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

type Client struct {
	url  string
	user string
	pass string
	http *http.Client
}

func New(url, user, pass string) *Client {
	return &Client{
		url:  url,
		user: user,
		pass: pass,
		http: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) Network() string { return "bitcoin" }

func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return chain.CallJSONRPC(ctx, c.http, c.url, c.user, c.pass, method, params)
}

func (c *Client) Head(ctx context.Context) (int64, string, error) {
	raw, err := c.call(ctx, "getblockchaininfo", []any{})
	if err != nil {
		return 0, "", err
	}
	var info struct {
		Blocks        int64  `json:"blocks"`
		BestBlockHash string `json:"bestblockhash"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return 0, "", err
	}
	return info.Blocks, info.BestBlockHash, nil
}

func (c *Client) TransfersTo(ctx context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error) {
	raw, err := c.call(ctx, "getreceivedbyaddress", []any{addr, 0})
	if err != nil {
		return c.listUnspent(ctx, addr, asset)
	}
	var recvd float64
	if err := json.Unmarshal(raw, &recvd); err != nil {
		return nil, err
	}
	if recvd == 0 {
		return nil, nil
	}
	amount := decimal.NewFromFloat(recvd)
	head, hash, _ := c.Head(ctx)
	return []domain.ObservedTransfer{{
		TxHash:        "recv:" + addr,
		ToAddress:     addr,
		Amount:        amount,
		AssetCode:     asset.Code,
		Network:       "bitcoin",
		BlockHeight:   head,
		BlockHash:     hash,
		Confirmations: 0,
	}}, nil
}

func (c *Client) listUnspent(ctx context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error) {
	raw, err := c.call(ctx, "listunspent", []any{0, 9999999, []string{addr}})
	if err != nil {
		return nil, err
	}
	var utxos []struct {
		TxID          string  `json:"txid"`
		Amount        float64 `json:"amount"`
		Confirmations int     `json:"confirmations"`
		Height        int64   `json:"height"`
	}
	if err := json.Unmarshal(raw, &utxos); err != nil {
		return nil, err
	}
	out := make([]domain.ObservedTransfer, 0, len(utxos))
	for _, u := range utxos {
		out = append(out, domain.ObservedTransfer{
			TxHash:        u.TxID,
			ToAddress:     addr,
			Amount:        decimal.NewFromFloat(u.Amount),
			AssetCode:     asset.Code,
			Network:       "bitcoin",
			BlockHeight:   u.Height,
			Confirmations: u.Confirmations,
		})
	}
	return out, nil
}

func (c *Client) TxConfirmations(ctx context.Context, txHash string) (int, *int64, string, error) {
	if strings.HasPrefix(txHash, "recv:") {
		return 0, nil, "", nil
	}
	raw, err := c.call(ctx, "getrawtransaction", []any{txHash, true})
	if err != nil {
		raw, err = c.call(ctx, "gettransaction", []any{txHash})
		if err != nil {
			return 0, nil, "", err
		}
	}
	var tx struct {
		Confirmations int    `json:"confirmations"`
		BlockHash     string `json:"blockhash"`
		BlockHeight   int64  `json:"blockheight"`
		Height        int64  `json:"height"`
	}
	if err := json.Unmarshal(raw, &tx); err != nil {
		return 0, nil, "", err
	}
	h := tx.BlockHeight
	if h == 0 {
		h = tx.Height
	}
	var hp *int64
	if h > 0 {
		hp = &h
	}
	return tx.Confirmations, hp, tx.BlockHash, nil
}

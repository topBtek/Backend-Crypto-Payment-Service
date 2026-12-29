package tron

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/topbtek/crypto-payment-service/internal/chain"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

type Client struct {
	base string
	key  string
	http *http.Client
}

func New(base, apiKey string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"),
		key:  apiKey,
		http: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) Network() string { return "tron" }

func (c *Client) Head(ctx context.Context) (int64, string, error) {
	var out struct {
		BlockHeader struct {
			RawData struct {
				Number int64 `json:"number"`
			} `json:"raw_data"`
		} `json:"block_header"`
		BlockID string `json:"blockID"`
	}
	if err := c.get(ctx, "/wallet/getnowblock", &out); err != nil {
		return 0, "", err
	}
	return out.BlockHeader.RawData.Number, out.BlockID, nil
}

func (c *Client) TransfersTo(ctx context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error) {
	if asset.Native {
		return c.trxBalance(ctx, addr, asset)
	}
	return c.trc20(ctx, addr, asset)
}

func (c *Client) trxBalance(ctx context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error) {
	var out struct {
		Balance int64 `json:"balance"`
	}
	body := map[string]string{"address": addr, "visible": "true"}
	if err := c.post(ctx, "/wallet/getaccount", body, &out); err != nil {
		return nil, err
	}
	if out.Balance == 0 {
		return nil, nil
	}
	head, _, _ := c.Head(ctx)
	amount := chain.FromAtomic(decimal.NewFromInt(out.Balance), asset.Decimals)
	return []domain.ObservedTransfer{{
		TxHash:        "balance:" + addr,
		ToAddress:     addr,
		Amount:        amount,
		AssetCode:     asset.Code,
		Network:       "tron",
		BlockHeight:   head,
		Confirmations: 1,
	}}, nil
}

func (c *Client) trc20(ctx context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error) {
	path := fmt.Sprintf("/v1/accounts/%s/transactions/trc20?only_to=true&limit=50&contract_address=%s", addr, asset.ContractAddress)
	var out struct {
		Data []struct {
			TransactionID string `json:"transaction_id"`
			From          string `json:"from"`
			To            string `json:"to"`
			Value         string `json:"value"`
			BlockTs       int64  `json:"block_timestamp"`
		} `json:"data"`
	}
	if err := c.get(ctx, path, &out); err != nil {
		return nil, err
	}
	head, _, _ := c.Head(ctx)
	var res []domain.ObservedTransfer
	for _, row := range out.Data {
		atomic, err := decimal.NewFromString(row.Value)
		if err != nil {
			continue
		}
		res = append(res, domain.ObservedTransfer{
			TxHash:        row.TransactionID,
			FromAddress:   row.From,
			ToAddress:     row.To,
			Amount:        chain.FromAtomic(atomic, asset.Decimals),
			AssetCode:     asset.Code,
			Network:       "tron",
			BlockHeight:   head,
			Confirmations: 1,
			Contract:      asset.ContractAddress,
		})
	}
	return res, nil
}

func (c *Client) TxConfirmations(ctx context.Context, txHash string) (int, *int64, string, error) {
	if strings.HasPrefix(txHash, "balance:") {
		return 999, nil, "", nil
	}
	var out struct {
		BlockNumber int64  `json:"blockNumber"`
		ID          string `json:"id"`
		Ret         []struct {
			ContractRet string `json:"contractRet"`
		} `json:"ret"`
	}
	if err := c.post(ctx, "/wallet/gettransactioninfobyid", map[string]string{"value": txHash}, &out); err != nil {
		return 0, nil, "", err
	}
	head, hash, err := c.Head(ctx)
	if err != nil {
		return 0, nil, "", err
	}
	conf := int(head - out.BlockNumber + 1)
	if conf < 0 {
		conf = 0
	}
	h := out.BlockNumber
	return conf, &h, hash, nil
}

func (c *Client) get(ctx context.Context, path string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, dest)
}

func (c *Client) post(ctx context.Context, path string, payload, dest any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, dest)
}

func (c *Client) do(req *http.Request, dest any) error {
	if c.key != "" {
		req.Header.Set("TRON-PRO-API-KEY", c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("tron http %d: %s", resp.StatusCode, string(body))
	}
	if dest == nil {
		return nil
	}
	return json.Unmarshal(body, dest)
}

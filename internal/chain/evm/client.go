package evm

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/topbtek/crypto-payment-service/internal/chain"
	"github.com/topbtek/crypto-payment-service/internal/domain"
)

const transferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

type Client struct {
	network string
	url     string
	http    *http.Client
}

func New(network, url string) *Client {
	return &Client{
		network: network,
		url:     url,
		http:    &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) Network() string { return c.network }

func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return chain.CallJSONRPC(ctx, c.http, c.url, "", "", method, params)
}

func (c *Client) Head(ctx context.Context) (int64, string, error) {
	raw, err := c.call(ctx, "eth_blockNumber", []any{})
	if err != nil {
		return 0, "", err
	}
	var hexn string
	if err := json.Unmarshal(raw, &hexn); err != nil {
		return 0, "", err
	}
	n, err := parseHexUint(hexn)
	if err != nil {
		return 0, "", err
	}
	return int64(n), "", nil
}

func (c *Client) TransfersTo(ctx context.Context, addr string, asset domain.Asset) ([]domain.ObservedTransfer, error) {
	addr = strings.ToLower(addr)
	head, _, err := c.Head(ctx)
	if err != nil {
		return nil, err
	}
	from := head - 2000
	if from < 0 {
		from = 0
	}
	if asset.Native {
		return c.nativeIncoming(ctx, addr, asset, head)
	}
	return c.erc20Incoming(ctx, addr, asset, from, head)
}

func (c *Client) nativeIncoming(ctx context.Context, addr string, asset domain.Asset, head int64) ([]domain.ObservedTransfer, error) {
	raw, err := c.call(ctx, "eth_getBalance", []any{addr, "latest"})
	if err != nil {
		return nil, err
	}
	var hexbal string
	if err := json.Unmarshal(raw, &hexbal); err != nil {
		return nil, err
	}
	wei, err := parseHexBig(hexbal)
	if err != nil {
		return nil, err
	}
	if wei.Sign() == 0 {
		return nil, nil
	}
	amount := chain.FromAtomic(decimal.NewFromBigInt(wei, 0), asset.Decimals)
	return []domain.ObservedTransfer{{
		TxHash:        "balance:" + addr,
		ToAddress:     addr,
		Amount:        amount,
		AssetCode:     asset.Code,
		Network:       c.network,
		BlockHeight:   head,
		Confirmations: 1,
	}}, nil
}

func (c *Client) erc20Incoming(ctx context.Context, addr string, asset domain.Asset, from, head int64) ([]domain.ObservedTransfer, error) {
	padded := padTopicAddress(addr)
	raw, err := c.call(ctx, "eth_getLogs", []any{map[string]any{
		"fromBlock": fmt.Sprintf("0x%x", from),
		"toBlock":   "latest",
		"address":   asset.ContractAddress,
		"topics":    []any{transferTopic, nil, padded},
	}})
	if err != nil {
		return nil, err
	}
	var logs []struct {
		Address         string   `json:"address"`
		Topics          []string `json:"topics"`
		Data            string   `json:"data"`
		BlockNumber     string   `json:"blockNumber"`
		TransactionHash string   `json:"transactionHash"`
		BlockHash       string   `json:"blockHash"`
	}
	if err := json.Unmarshal(raw, &logs); err != nil {
		return nil, err
	}
	out := make([]domain.ObservedTransfer, 0, len(logs))
	for _, lg := range logs {
		amt, err := parseHexBig(lg.Data)
		if err != nil {
			continue
		}
		height, _ := parseHexUint(lg.BlockNumber)
		fromAddr := ""
		if len(lg.Topics) >= 2 && len(lg.Topics[1]) >= 42 {
			fromAddr = "0x" + lg.Topics[1][len(lg.Topics[1])-40:]
		}
		conf := int(head - int64(height) + 1)
		if conf < 0 {
			conf = 0
		}
		out = append(out, domain.ObservedTransfer{
			TxHash:        lg.TransactionHash,
			FromAddress:   strings.ToLower(fromAddr),
			ToAddress:     addr,
			Amount:        chain.FromAtomic(decimal.NewFromBigInt(amt, 0), asset.Decimals),
			AssetCode:     asset.Code,
			Network:       c.network,
			BlockHeight:   int64(height),
			BlockHash:     lg.BlockHash,
			Confirmations: conf,
			Contract:      lg.Address,
		})
	}
	return out, nil
}

func (c *Client) TxConfirmations(ctx context.Context, txHash string) (int, *int64, string, error) {
	if strings.HasPrefix(txHash, "balance:") {
		return 999, nil, "", nil
	}
	raw, err := c.call(ctx, "eth_getTransactionReceipt", []any{txHash})
	if err != nil {
		return 0, nil, "", err
	}
	if string(raw) == "null" {
		return 0, nil, "", nil
	}
	var rec struct {
		BlockNumber string `json:"blockNumber"`
		BlockHash   string `json:"blockHash"`
		Status      string `json:"status"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		return 0, nil, "", err
	}
	height, err := parseHexUint(rec.BlockNumber)
	if err != nil {
		return 0, nil, rec.BlockHash, err
	}
	head, _, err := c.Head(ctx)
	if err != nil {
		return 0, nil, rec.BlockHash, err
	}
	conf := int(head - int64(height) + 1)
	if conf < 0 {
		conf = 0
	}
	h := int64(height)
	return conf, &h, rec.BlockHash, nil
}

func parseHexUint(s string) (uint64, error) {
	s = strings.TrimPrefix(strings.ToLower(s), "0x")
	if s == "" {
		return 0, nil
	}
	return strconv.ParseUint(s, 16, 64)
}

func parseHexBig(s string) (*big.Int, error) {
	s = strings.TrimPrefix(strings.ToLower(s), "0x")
	if s == "" {
		return big.NewInt(0), nil
	}
	n := new(big.Int)
	if _, ok := n.SetString(s, 16); !ok {
		return nil, fmt.Errorf("invalid hex amount")
	}
	return n, nil
}

func padTopicAddress(addr string) string {
	addr = strings.TrimPrefix(strings.ToLower(addr), "0x")
	b, err := hex.DecodeString(addr)
	if err != nil || len(b) != 20 {
		return "0x" + strings.Repeat("0", 24) + addr
	}
	return "0x" + strings.Repeat("0", 24) + addr
}

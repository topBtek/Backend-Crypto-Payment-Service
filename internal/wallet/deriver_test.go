package wallet

import (
	"strings"
	"testing"
)

func TestDeriveDeterministicAndUnique(t *testing.T) {
	d := NewDeriver("unit-test-master-seed-please-change-me-32+")
	eth0, err := d.Derive("ethereum", 0)
	if err != nil {
		t.Fatal(err)
	}
	eth0b, _ := d.Derive("ethereum", 0)
	eth1, _ := d.Derive("ethereum", 1)
	if eth0 != eth0b {
		t.Fatal("derivation must be deterministic")
	}
	if eth0 == eth1 {
		t.Fatal("indexes must yield different addresses")
	}
	if !strings.HasPrefix(eth0, "0x") || len(eth0) != 42 {
		t.Fatalf("bad evm address %s", eth0)
	}

	btc, err := d.Derive("bitcoin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(btc, "bc1") {
		t.Fatalf("expected bech32, got %s", btc)
	}

	trx, err := d.Derive("tron", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(trx, "T") {
		t.Fatalf("expected tron address, got %s", trx)
	}

	if _, err := d.Derive("solana", 0); err == nil {
		t.Fatal("unsupported network should error")
	}
}

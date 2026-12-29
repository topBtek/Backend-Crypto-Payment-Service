package domain

import "testing"

func TestPaymentWatchableAndTerminal(t *testing.T) {
	pending := Payment{Status: PaymentPending}
	if !pending.IsWatchable() || pending.IsTerminal() || !pending.CanCancel() {
		t.Fatal("pending")
	}
	confirmed := Payment{Status: PaymentConfirmed}
	if confirmed.IsWatchable() || !confirmed.IsTerminal() || confirmed.CanCancel() {
		t.Fatal("confirmed")
	}
	under := Payment{Status: PaymentUnderpaid}
	if !under.IsWatchable() || under.IsTerminal() {
		t.Fatal("underpaid stays watchable for top-ups")
	}
}
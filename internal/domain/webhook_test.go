package domain

import (
	"testing"
	"time"
)

func TestEventForStatus(t *testing.T) {
	ev, ok := EventForStatus(PaymentConfirmed)
	if !ok || ev != EventPaymentConfirmed {
		t.Fatalf("got %s %v", ev, ok)
	}
	if _, ok := EventForStatus(PaymentPending); ok {
		t.Fatal("pending should not emit")
	}
}

func TestBackoffGrows(t *testing.T) {
	a := Backoff(1)
	b := Backoff(2)
	if b <= a {
		t.Fatalf("expected growth %s vs %s", a, b)
	}
	if Backoff(20) > 64*time.Minute {
		t.Fatal("backoff must cap")
	}
}

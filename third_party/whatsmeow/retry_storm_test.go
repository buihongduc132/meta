package whatsmeow

import (
	"errors"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func TestMacFailureClassification(t *testing.T) {
	for _, err := range []error{errors.New("failed to decrypt prekey message: no valid sessions"), errors.New("failed to verify ciphertext MAC"), errors.New("mismatching MAC")} {
		if !isRetryStormMacFailure(err) {
			t.Fatalf("failed to classify %v", err)
		}
	}
	if isRetryStormMacFailure(nil) || isRetryStormMacFailure(errors.New("network timeout")) {
		t.Fatal("non-MAC errors must remain retryable")
	}
}

func TestRetryStormPerDeviceAndWindow(t *testing.T) {
	var limiter retryStormLimiter
	a := types.JID{User: "42", Device: 1, Server: types.MessengerServer}
	b := types.JID{User: "42", Device: 23, Server: types.MessengerServer}
	start := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	for i := 0; i < retryStormLimit; i++ {
		if ok, alert := limiter.allow(a, start); !ok || alert {
			t.Fatalf("allow %d = %t,%t", i, ok, alert)
		}
	}
	if ok, alert := limiter.allow(a, start); ok || !alert {
		t.Fatalf("first excess must suppress+alert: %t,%t", ok, alert)
	}
	if ok, alert := limiter.allow(a, start); ok || alert {
		t.Fatalf("second excess must suppress without log storm: %t,%t", ok, alert)
	}
	if ok, _ := limiter.allow(b, start); !ok {
		t.Fatal("separate peer device was incorrectly blocked")
	}
	if ok, _ := limiter.allow(a, start.Add(retryStormWindow+time.Second)); !ok {
		t.Fatal("window never recovered")
	}
}

func TestRetryStormConcurrency(t *testing.T) {
	var limiter retryStormLimiter
	a := types.JID{User: "42", Device: 1, Server: types.MessengerServer}
	now := time.Now()
	var wg sync.WaitGroup
	var mu sync.Mutex
	permitted, alerted := 0, 0
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, alert := limiter.allow(a, now)
			mu.Lock()
			defer mu.Unlock()
			if ok {
				permitted++
			}
			if alert {
				alerted++
			}
		}()
	}
	wg.Wait()
	if permitted != retryStormLimit || alerted != 1 {
		t.Fatalf("permitted %d, alerts %d", permitted, alerted)
	}
}

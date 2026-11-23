package whatsmeow

import (
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// Messenger peers with irrecoverable E2EE sessions can resend a different broken
// prekey message every second.  The original per-message retry cap does not
// bound the number of retry receipts sent to one failing peer device.
const (
	retryStormWindow = 15 * time.Minute
	retryStormLimit  = 8
)

type retryStormEntry struct {
	first    time.Time
	attempts int
	alerted  bool
}

type retryStormLimiter struct {
	mu       sync.Mutex
	attempts map[types.JID]retryStormEntry
}

// allow returns permission and a single-alert flag for the first suppression.
// Locks protect concurrent async decrypt workers. Old peers are pruned to avoid
// growing the in-memory map indefinitely over a long-running bridge lifetime.
func (lim *retryStormLimiter) allow(peer types.JID, now time.Time) (bool, bool) {
	lim.mu.Lock()
	defer lim.mu.Unlock()
	if lim.attempts == nil {
		lim.attempts = make(map[types.JID]retryStormEntry)
	}
	current, known := lim.attempts[peer]
	if !known || !now.Before(current.first.Add(retryStormWindow)) {
		current = retryStormEntry{first: now}
		// Prune on new windows, but not per-message (avoids hot-path scans).
		for id, old := range lim.attempts {
			if !now.Before(old.first.Add(retryStormWindow)) {
				delete(lim.attempts, id)
			}
		}
	}
	current.attempts++
	if current.attempts <= retryStormLimit {
		lim.attempts[peer] = current
		return true, false
	}
	firstAlert := !current.alerted
	current.alerted = true
	lim.attempts[peer] = current
	return false, firstAlert
}

// libsignal wraps invalid ciphertext MAC as "no valid sessions" in the current
// Messenger fork. Do not block valid retry receipts for unrelated I/O failures.
func isRetryStormMacFailure(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no valid sessions") || strings.Contains(msg, "mismatching mac") || strings.Contains(msg, "ciphertext mac")
}

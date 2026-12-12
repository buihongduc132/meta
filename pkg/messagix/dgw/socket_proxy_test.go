package dgw

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
)

type countingRT struct{ n atomic.Int32 }

func (c *countingRT) RoundTrip(*http.Request) (*http.Response, error) {
	c.n.Add(1)
	return nil, http.ErrAbortHandler
}

// A proxy configured after NewSocket rebuilds the HTTP client; Connect must
// dial with the CURRENT client from GetHTTPClient, not the stale DialOpts copy.
func TestConnectUsesCurrentHTTPClient(t *testing.T) {
	stale, current := &countingRT{}, &countingRT{}
	s := NewSocket(SocketOptions{WSURL: "wss://example.invalid/ws", GetCookies: func() string { return "" }})
	s.DialOpts.HTTPClient = &http.Client{Transport: stale}
	s.GetHTTPClient = func() *http.Client { return &http.Client{Transport: current} }
	_ = s.Connect(context.Background())
	if current.n.Load() != 1 || stale.n.Load() != 0 {
		t.Fatalf("dial used stale client: current=%d stale=%d", current.n.Load(), stale.n.Load())
	}
}

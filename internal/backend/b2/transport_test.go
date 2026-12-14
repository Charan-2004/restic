package b2

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

type errorRoundTripper func(*http.Request) (*http.Response, error)

func (f errorRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSniffingRoundTripper(t *testing.T) {
	first := errors.New("connection refused")
	latest := errors.New("proxy unavailable")
	transportTimeout := fmt.Errorf("proxy handshake: %w", context.DeadlineExceeded)
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	for _, tt := range []struct {
		name  string
		prior []error
		ctx   context.Context
		err   error
		want  error
	}{
		{"preserves latest failure on deadline", []error{first, latest}, expired, fmt.Errorf("request: %w", context.DeadlineExceeded), latest},
		{"ignores cancellation without prior failure", nil, canceled, context.Canceled, nil},
		{"retains transport timeout on live context", []error{first}, context.Background(), transportTimeout, transportTimeout},
		{"retains unrelated failure on expired context", []error{first}, expired, latest, latest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var transportErr error
			sniffer := &sniffingRoundTripper{RoundTripper: errorRoundTripper(func(*http.Request) (*http.Response, error) {
				return nil, transportErr
			})}
			roundTrip := func(ctx context.Context, want error) {
				t.Helper()
				transportErr = want
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.invalid", nil)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := sniffer.RoundTrip(req); err != want {
					t.Fatalf("RoundTrip error = %v, want %v", err, want)
				}
			}
			for _, err := range tt.prior {
				roundTrip(context.Background(), err)
			}
			roundTrip(tt.ctx, tt.err)
			if sniffer.lastErr != tt.want {
				t.Errorf("captured error = %v, want %v", sniffer.lastErr, tt.want)
			}
		})
	}
}

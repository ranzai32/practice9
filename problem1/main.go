package main

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"time"
)

type RetryConfig struct {
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
}

func IsRetryable(resp *http.Response, err error) bool {
	if err != nil {
		return true // network error
	}
	switch resp.StatusCode {
	case 429, 500, 502, 503, 504:
		return true
	}
	return false
}

func CalculateBackoff(attempt int, cfg RetryConfig) time.Duration {
	backoff := cfg.BaseDelay * time.Duration(math.Pow(2, float64(attempt)))
	if backoff > cfg.MaxDelay {
		backoff = cfg.MaxDelay
	}
	return time.Duration(rand.Int63n(int64(backoff)))
}

type PaymentClient struct {
	httpClient *http.Client
	cfg        RetryConfig
}

func NewPaymentClient(cfg RetryConfig) *PaymentClient {
	return &PaymentClient{
		httpClient: &http.Client{Timeout: 5 * time.Second},
		cfg:        cfg,
	}
}

func (c *PaymentClient) ExecutePayment(ctx context.Context, url string) (*http.Response, error) {
	var resp *http.Response
	var err error

	for attempt := 0; attempt < c.cfg.MaxRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
		resp, err = c.httpClient.Do(req)

		if !IsRetryable(resp, err) {
			fmt.Printf("attempt %d: success!\n", attempt+1)
			return resp, err
		}

		if attempt == c.cfg.MaxRetries-1 {
			break
		}

		wait := CalculateBackoff(attempt, c.cfg)
		if resp != nil {
			fmt.Printf("attempt %d failed (%d): waiting ~%v before next retry...\n",
				attempt+1, resp.StatusCode, wait)
		} else {
			fmt.Printf("attempt %d failed (network error): waiting ~%v before next retry...\n",
				attempt+1, wait)
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	return resp, err
}

func main() {
	rand.Seed(time.Now().UnixNano())

	var requestCount int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt32(&requestCount, 1)
		if count <= 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"success"}`))
	}))
	defer server.Close()

	cfg := RetryConfig{
		MaxRetries: 5,
		BaseDelay:  500 * time.Millisecond,
		MaxDelay:   5 * time.Second,
	}

	client := NewPaymentClient(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resp, err := client.ExecutePayment(ctx, server.URL)
	if err != nil {
		fmt.Printf("payment failed: %v\n", err)
		return
	}
	fmt.Printf("final status: %d\n", resp.StatusCode)
}

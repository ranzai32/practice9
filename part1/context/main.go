package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"
)

type RetryConfig struct {
	maxRetries int
	baseDelay  time.Duration
	maxDelay   time.Duration
}

func doSomethingUnreliable() error {
	if rand.Intn(10) < 7 {
		return errors.New("temporary failure")
	}
	return nil
}

func Retry(ctx context.Context, cfg RetryConfig) error {
	var err error
	for attempt := 0; attempt < cfg.maxRetries; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = doSomethingUnreliable()
		if err == nil {
			fmt.Println("operation succeeded!")
			return nil
		}
		if attempt == cfg.maxRetries-1 {
			return err
		}
		backoff := cfg.baseDelay * time.Duration(math.Pow(2, float64(attempt)))
		if backoff > cfg.maxDelay {
			backoff = cfg.maxDelay
		}
		jitter := time.Duration(rand.Int63n(int64(backoff)))
		fmt.Printf("attempt %d failed, waiting ~%v (max backoff: %v)...\n", attempt+1, jitter, backoff)
		time.Sleep(jitter)
	}
	return err
}

func main() {
	rand.Seed(time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg := RetryConfig{
		maxRetries: 5,
		baseDelay:  100 * time.Millisecond,
		maxDelay:   5 * time.Second,
	}

	if err := Retry(ctx, cfg); err != nil {
		fmt.Printf("failed: %v\n", err)
	}
}

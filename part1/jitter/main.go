package main

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"
)

func doSomethingUnreliable() error {
	if rand.Intn(10) < 7 {
		fmt.Println("operation failed, retrying...")
		return errors.New("temporary failure")
	}
	fmt.Println("operation succeeded!")
	return nil
}

func main() {
	var err error
	const maxRetries = 5
	baseDelay := 100 * time.Millisecond
	maxDelay := 5 * time.Second
	rand.Seed(time.Now().UnixNano())

	for attempt := 0; attempt < maxRetries; attempt++ {
		err = doSomethingUnreliable()
		if err == nil {
			break
		}
		if attempt == maxRetries-1 {
			break
		}
		backoffTime := baseDelay * time.Duration(math.Pow(2, float64(attempt)))
		if backoffTime > maxDelay {
			backoffTime = maxDelay
		}
		jitter := time.Duration(rand.Int63n(int64(backoffTime)))
		fmt.Printf("attempt %d failed, waiting ~%v (backoff %v + jitter) before next retry...\n",
			attempt+1, jitter, backoffTime)
		time.Sleep(jitter)
	}
	if err != nil {
		fmt.Printf("failed after %d attempts: %v\n", maxRetries, err)
	} else {
		fmt.Println("succeeded within retry limit.")
	}
}

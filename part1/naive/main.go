package main

import (
	"errors"
	"fmt"
	"math/rand"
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
	for {
		err = doSomethingUnreliable()
		if err == nil {
			break
		}
	}
	if err != nil {
		fmt.Printf("failed after multiple retries: %v\n", err)
	}
}

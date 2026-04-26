package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"
)

type Status string

const (
	StatusProcessing Status = "processing"
	StatusCompleted  Status = "completed"
)

type CachedResponse struct {
	StatusCode int
	Body       []byte
	Status     Status
}

type MemoryStore struct {
	mu   sync.Mutex
	data map[string]*CachedResponse
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{data: make(map[string]*CachedResponse)}
}

func (m *MemoryStore) Get(key string) (*CachedResponse, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	resp, exists := m.data[key]
	return resp, exists
}

func (m *MemoryStore) StartProcessing(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.data[key]; exists {
		return false
	}
	m.data[key] = &CachedResponse{Status: StatusProcessing}
	return true
}

func (m *MemoryStore) Finish(key string, status int, body []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if resp, exists := m.data[key]; exists {
		resp.StatusCode = status
		resp.Body = body
		resp.Status = StatusCompleted
	} else {
		m.data[key] = &CachedResponse{StatusCode: status, Body: body, Status: StatusCompleted}
	}
}

func IdempotencyMiddleware(store *MemoryStore, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		if key == "" {
			http.Error(w, "Idempotency-Key header required", http.StatusBadRequest)
			return
		}
		if cached, exists := store.Get(key); exists {
			if cached.Status == StatusCompleted {
				log.Printf("returning cached response for key: %s", key)
				w.WriteHeader(cached.StatusCode)
				w.Write(cached.Body)
			} else {
				log.Printf("duplicate request in progress for key: %s", key)
				http.Error(w, "duplicate request in progress", http.StatusConflict)
			}
			return
		}
		if !store.StartProcessing(key) {
			if cached, exists := store.Get(key); exists && cached.Status == StatusCompleted {
				w.WriteHeader(cached.StatusCode)
				w.Write(cached.Body)
			} else {
				http.Error(w, "duplicate request in progress", http.StatusConflict)
			}
			return
		}
		recorder := httptest.NewRecorder()
		next.ServeHTTP(recorder, r)
		store.Finish(key, recorder.Code, recorder.Body.Bytes())
		for k, vals := range recorder.Header() {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(recorder.Code)
		w.Write(recorder.Body.Bytes())
	})
}

type PaymentResponse struct {
	Status        string `json:"status"`
	Amount        int    `json:"amount"`
	TransactionID string `json:"transaction_id"`
}

func paymentHandler(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	log.Printf("processing started for key: %s", key)
	time.Sleep(2 * time.Second)
	txID := fmt.Sprintf("txn-%d", time.Now().UnixNano())
	resp := PaymentResponse{Status: "paid", Amount: 1000, TransactionID: txID}
	body, _ := json.Marshal(resp)
	log.Printf("processing completed for key: %s, txn: %s", key, txID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

func main() {
	store := NewMemoryStore()
	mux := http.NewServeMux()
	mux.Handle("/pay", IdempotencyMiddleware(store, http.HandlerFunc(paymentHandler)))

	server := httptest.NewServer(mux)
	defer server.Close()

	log.Printf("test server started at %s", server.URL)

	// simulate double-click attack: 7 concurrent requests with same key
	time.Sleep(100 * time.Millisecond)

	const idempotencyKey = "test-key-123"
	var wg sync.WaitGroup

	log.Println("--- launching 7 concurrent requests with same key ---")
	for i := 0; i < 7; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			req, _ := http.NewRequest("POST", server.URL+"/pay", nil)
			req.Header.Set("Idempotency-Key", idempotencyKey)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				log.Printf("goroutine %d: error: %v", n, err)
				return
			}
			defer resp.Body.Close()
			var buf = make([]byte, 1024)
			n2, _ := resp.Body.Read(buf)
			log.Printf("goroutine %d: status=%d body=%s", n, resp.StatusCode, string(buf[:n2]))
		}(i + 1)
	}
	wg.Wait()

	// after completion: send one more request with same key → must return cached result
	log.Println("--- sending request after completion (should return cached 200) ---")
	req, _ := http.NewRequest("POST", server.URL+"/pay", nil)
	req.Header.Set("Idempotency-Key", idempotencyKey)
	resp, _ := http.DefaultClient.Do(req)
	var buf = make([]byte, 1024)
	n, _ := resp.Body.Read(buf)
	log.Printf("final request: status=%d body=%s", resp.StatusCode, string(buf[:n]))
}

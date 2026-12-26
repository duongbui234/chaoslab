package chaoslab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"chaoslab/internal/fakepay"
	"chaoslab/internal/order"
	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

// Bài test ngày 1, giờ chạy trên code thật của order và fakepay. Sổ và nhật ký nằm trong
// bộ nhớ và đồng hồ là giả, nên nó không cần Docker và xong gần như tức thì.
// Bản chạy trên PostgreSQL và Toxiproxy ở internal/scenario.

type memory struct {
	mu       sync.Mutex
	keys     map[string]bool
	charges  int
	requests int
}

func (m *memory) Record(_ context.Context, _, key string, _ fakepay.Charge) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if key != "" && m.keys[key] {
		return false, nil
	}
	m.keys[key] = true
	m.charges++
	return true, nil
}

func (m *memory) Append(_ context.Context, e runlog.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e.Kind == runlog.RequestReceived {
		m.requests++
	}
	return nil
}

func TestDoubleCharge(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		delay                     time.Duration
		idempotent                bool
		wantRequests, wantCharges int
	}{
		{"đối chứng: không có lỗi", 0, false, 1, 1},
		{"trả lời trễ, idempotency tắt", 5 * time.Second, false, 3, 3},
		{"trả lời trễ, idempotency bật", 5 * time.Second, true, 3, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { // đồng hồ giả, không phải chờ thật
				m := &memory{keys: map[string]bool{}}
				srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					fakepay.Server{Ledger: m, Log: m}.ServeHTTP(w, r)
					time.Sleep(tc.delay) // tiền đã trừ; trả lời chỉ được gửi đi khi hàm này kết thúc
				}))
				pay := order.Payment{URL: srv.URL, HTTP: srv.Client(), Timeout: 2 * time.Second, Attempts: 3, Log: m}
				err := pay.Charge(t.Context(), run.Config{ID: "r-1", Idempotent: tc.idempotent}, order.Order{ID: "o-1", Amount: 250_000})
				synctest.Sleep(time.Minute) // đợi mọi request kết thúc rồi mới đếm

				if (err == nil) != (tc.delay == 0) {
					t.Fatalf("err = %v", err)
				}
				m.mu.Lock()
				defer m.mu.Unlock()
				if m.requests != tc.wantRequests || m.charges != tc.wantCharges {
					t.Fatalf("requests = %d, charges = %d; muốn %d và %d",
						m.requests, m.charges, tc.wantRequests, tc.wantCharges)
				}
			})
		})
	}
}

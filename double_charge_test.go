package chaoslab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// fakepay là cổng thanh toán giả: trừ tiền trước, trả lời sau.
type fakepay struct {
	mu                sync.Mutex
	idempotent        bool          // công tắc bật/tắt pattern
	delay             time.Duration // lỗi được tiêm: trả lời trễ
	seen              map[string]bool
	requests, charges int
}

func (p *fakepay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	p.mu.Lock()
	p.requests++
	if !p.idempotent || !p.seen[key] {
		p.seen[key] = true
		p.charges++ // tiền đã bị trừ
	}
	p.mu.Unlock()
	time.Sleep(p.delay)
}

// pay gọi tối đa 3 lần, mỗi lần chờ 2 giây, dùng chung một key cho cả đơn.
func pay(c *http.Client, url, order string) {
	for range 3 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		req, _ := http.NewRequestWithContext(ctx, "POST", url, nil)
		req.Header.Set("Idempotency-Key", "charge-"+order)
		res, err := c.Do(req)
		cancel()
		if err == nil {
			res.Body.Close()
			return
		}
	}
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
				p := &fakepay{idempotent: tc.idempotent, delay: tc.delay, seen: map[string]bool{}}
				srv := httptest.NewTestServer(t, p)
				pay(srv.Client(), srv.URL, "o-1")
				synctest.Sleep(time.Minute) // đợi mọi request kết thúc rồi mới đếm

				p.mu.Lock()
				defer p.mu.Unlock()
				if p.requests != tc.wantRequests || p.charges != tc.wantCharges {
					t.Fatalf("requests = %d, charges = %d; muốn %d và %d",
						p.requests, p.charges, tc.wantRequests, tc.wantCharges)
				}
			})
		})
	}
}

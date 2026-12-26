// Package scenario chạy một lab từ đầu đến cuối và trả về bằng chứng.
// Test và (từ tuần 2) CLI dùng chung các hàm ở đây.
package scenario

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"chaoslab/internal/fakepay"
	"chaoslab/internal/order"
	"chaoslab/internal/runlog"
)

// Config là toàn bộ những gì được phép khác nhau giữa hai lần chạy.
type Config struct {
	Name          string
	Idempotent    bool
	ResponseDelay time.Duration
}

const (
	attemptTimeout = 300 * time.Millisecond
	maxAttempts    = 3
)

// DoubleCharge đặt đúng một đơn hàng rồi kiểm tra khách bị trừ tiền mấy lần.
func DoubleCharge(ctx context.Context, pool *pgxpool.Pool, cfg Config) (Result, error) {
	runID := rand.Text()
	log := runlog.Postgres{Pool: pool, RunID: runID}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Result{}, err
	}
	srv := &http.Server{Handler: &fakepay.Server{
		Ledger:        fakepay.PostgresLedger{Pool: pool, RunID: runID},
		Log:           log,
		Idempotent:    cfg.Idempotent,
		ResponseDelay: cfg.ResponseDelay,
	}}
	defer srv.Close()
	go srv.Serve(ln)

	orders := order.Service{
		Pool:  pool,
		RunID: runID,
		Log:   log,
		Payment: order.Payment{
			URL:      "http://" + ln.Addr().String(),
			HTTP:     &http.Client{Transport: &http.Transport{}},
			Timeout:  attemptTimeout,
			Attempts: maxAttempts,
			Log:      log,
		},
	}
	err = orders.Place(ctx, order.Order{ID: "o-1", Amount: 250_000})
	if err != nil && !errors.Is(err, order.ErrUnconfirmed) {
		return Result{}, err
	}

	// Client đã bỏ cuộc nhưng fakepay có thể vẫn đang xử lý. Shutdown đợi mọi request
	// kết thúc, nên sau dòng này sổ không thể thay đổi nữa và đếm mới có nghĩa.
	if err := srv.Shutdown(ctx); err != nil {
		return Result{}, err
	}
	return check(ctx, pool, cfg.Name, runID)
}

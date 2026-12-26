package scenario

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"chaoslab/internal/db"
	"chaoslab/internal/fakepay"
	"chaoslab/internal/order"
	"chaoslab/internal/runlog"
)

// pool trỏ tới PostgreSQL tạm, dùng chung cho cả package. Nil khi chạy với -short.
var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}
	code, err := withPostgres(context.Background(), m.Run)
	if err != nil {
		fmt.Fprintln(os.Stderr, "không dựng được PostgreSQL cho test (Docker có đang chạy không?):", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func withPostgres(ctx context.Context, run func() int) (code int, err error) {
	c, err := postgres.Run(ctx, "postgres:18.7-alpine", postgres.BasicWaitStrategies())
	defer testcontainers.TerminateContainer(c)
	if err != nil {
		return 0, err
	}
	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return 0, err
	}
	if pool, err = pgxpool.New(ctx, url); err != nil {
		return 0, err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return 0, err
	}
	return run(), nil
}

func needsPostgres(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("cần Docker")
	}
}

func TestDoubleCharge(t *testing.T) {
	needsPostgres(t)
	cases := []struct {
		Config
		wantRequests, wantCharges int
		wantStatus                string
	}{
		{Config{Name: "đối chứng: không có lỗi"}, 1, 1, order.StatusPaid},
		{Config{Name: "trả lời trễ, idempotency tắt", ResponseDelay: 5 * time.Second}, 3, 3, order.StatusPaymentUnknown},
		{Config{Name: "trả lời trễ, idempotency bật", ResponseDelay: 5 * time.Second, Idempotent: true}, 3, 1, order.StatusPaymentUnknown},
	}

	results := make([]Result, len(cases))
	t.Cleanup(func() { // chạy sau khi mọi ca song song đã xong
		var b strings.Builder
		WriteTable(&b, results)
		fmt.Fprintf(&b, "\nTimeline của ca %q:\n", results[1].Name)
		WriteTimeline(&b, results[1])
		t.Log("\n" + b.String())
	})

	for i, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			got, err := DoubleCharge(t.Context(), pool, tc.Config)
			if err != nil {
				t.Fatal(err)
			}
			results[i] = got
			// Kiểm tra số request trước: "chỉ trừ một lần" cũng đúng khi lỗi chưa hề xảy ra.
			if got.Requests != tc.wantRequests {
				t.Fatalf("lỗi không xảy ra như dự kiến: requests = %d, muốn %d", got.Requests, tc.wantRequests)
			}
			if got.Charges != tc.wantCharges || got.OrderStatus != tc.wantStatus {
				t.Fatalf("charges = %d, status = %s; muốn %d, %s",
					got.Charges, got.OrderStatus, tc.wantCharges, tc.wantStatus)
			}
			// Bộ kiểm tra phải báo SAI khi khách bị trừ nhiều lần, nếu không nó vô dụng.
			if want := tc.wantCharges == 1; got.OK() != want {
				t.Fatalf("OK() = %v, muốn %v", got.OK(), want)
			}
		})
	}
}

// Mười request cùng key đến cùng lúc: chỉ một được trừ tiền, chín request kia
// vẫn phải nhận được trả lời thành công.
func TestParallelSameKey(t *testing.T) {
	needsPostgres(t)
	const n = 10
	runID := rand.Text()
	log := runlog.Postgres{Pool: pool, RunID: runID}
	srv := httptest.NewServer(&fakepay.Server{
		Ledger:     fakepay.PostgresLedger{Pool: pool, RunID: runID},
		Log:        log,
		Idempotent: true,
	})
	defer srv.Close()
	pay := order.Payment{URL: srv.URL, HTTP: &http.Client{Transport: &http.Transport{}}, Timeout: 10 * time.Second, Attempts: 1, Log: log}

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if err := pay.Charge(t.Context(), order.Order{ID: "o-1", Amount: 250_000}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	var requests, charges int
	err := pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM run_events WHERE run_id = $1 AND kind = $2),
		       (SELECT count(*) FROM ledger WHERE run_id = $1)`,
		runID, runlog.RequestReceived).Scan(&requests, &charges)
	if err != nil {
		t.Fatal(err)
	}
	if requests != n || charges != 1 {
		t.Fatalf("requests = %d, charges = %d; muốn %d và 1", requests, charges, n)
	}
}

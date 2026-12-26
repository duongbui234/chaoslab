package scenario

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	toxiserver "github.com/Shopify/toxiproxy/v2"
	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"chaoslab/internal/db"
	"chaoslab/internal/fakepay"
	"chaoslab/internal/order"
	"chaoslab/internal/run"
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

func withPostgres(ctx context.Context, tests func() int) (code int, err error) {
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
	return tests(), nil
}

func needsPostgres(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("cần Docker")
	}
}

// newEnv dựng hệ thống giống compose.yaml nhưng trong tiến trình test, kể cả một Toxiproxy
// thật. Mỗi ca có proxy riêng nên các ca chạy song song được.
func newEnv(t *testing.T) Env {
	log := runlog.Postgres{Pool: pool}
	pay := httptest.NewServer(fakepay.Server{Ledger: fakepay.PostgresLedger{Pool: pool}, Log: log})
	t.Cleanup(pay.Close)

	toxi := toxiserver.NewServer(toxiserver.NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	api := httptest.NewServer(toxi.Routes())
	t.Cleanup(api.Close)
	client := toxiproxy.NewClient(api.URL)
	proxy, err := client.CreateProxy(PaymentProxy, "127.0.0.1:0", pay.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { proxy.Delete() })

	orders := httptest.NewServer(order.Service{Pool: pool, Log: log, Payment: order.NewPayment("http://"+proxy.Listen, log)})
	t.Cleanup(orders.Close)
	return Env{Pool: pool, OrderURL: orders.URL, Toxiproxy: client}
}

func TestDoubleCharge(t *testing.T) {
	needsPostgres(t)
	results := make([]Result, len(DoubleChargeCases))
	t.Cleanup(func() { // chạy sau khi mọi ca song song đã xong
		var b strings.Builder
		WriteReport(&b, results)
		t.Log("\n" + b.String())
	})

	for i, c := range DoubleChargeCases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			got, err := DoubleCharge(t.Context(), newEnv(t), c)
			if err != nil {
				t.Fatal(err)
			}
			results[i] = got
			if err := got.AsExpected(); err != nil {
				t.Fatal(err)
			}
			// Bộ kiểm tra phải báo SAI khi khách bị trừ nhiều lần, nếu không nó vô dụng.
			if want := c.Want.Charges == 1; got.OK() != want {
				t.Fatalf("OK() = %v, muốn %v", got.OK(), want)
			}
		})
	}
}

// Nhiều người đợi hơn số kết nối trong pool: vẫn phải lần lượt từng người và không đứng im.
func TestExclusive(t *testing.T) {
	needsPostgres(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var running atomic.Int32
	var wg sync.WaitGroup
	for range pool.Config().MaxConns + 5 {
		wg.Go(func() {
			err := Exclusive(ctx, pool, func() error {
				if n := running.Add(1); n != 1 {
					t.Errorf("%d lần chạy cùng lúc", n)
				}
				defer running.Add(-1)
				_, err := pool.Exec(ctx, `SELECT pg_sleep(0.005)`)
				return err
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

// Mười request cùng key đến cùng lúc: chỉ một được trừ tiền, chín request kia
// vẫn phải nhận được trả lời thành công.
func TestParallelSameKey(t *testing.T) {
	needsPostgres(t)
	const n = 10
	log := runlog.Postgres{Pool: pool}
	srv := httptest.NewServer(fakepay.Server{Ledger: fakepay.PostgresLedger{Pool: pool}, Log: log})
	defer srv.Close()
	pay := order.NewPayment(srv.URL, log)
	pay.Timeout, pay.Attempts = 10*time.Second, 1
	cfg := run.Config{ID: rand.Text(), Idempotent: true}

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if err := pay.Charge(t.Context(), cfg, order.Order{ID: "o-1", Amount: 250_000}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	var requests, charges int
	err := pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM run_events WHERE run_id = $1 AND kind = $2),
		       (SELECT count(*) FROM ledger WHERE run_id = $1)`,
		cfg.ID, runlog.RequestReceived).Scan(&requests, &charges)
	if err != nil {
		t.Fatal(err)
	}
	if requests != n || charges != 1 {
		t.Fatalf("requests = %d, charges = %d; muốn %d và 1", requests, charges, n)
	}
}

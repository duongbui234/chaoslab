package scenario

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	toxiserver "github.com/Shopify/toxiproxy/v2"
	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
	"github.com/jackc/pgx/v5/pgxpool"
	natsserver "github.com/nats-io/nats-server/v2/server"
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

// admin nối tới PostgreSQL tạm, dùng chung cho cả package. Nil khi chạy với -short.
var admin *pgxpool.Pool

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "chaoslab")
	if err != nil {
		panic(err)
	}
	code := 1
	if err := buildBinary(dir); err != nil {
		fmt.Fprintln(os.Stderr, "không biên dịch được cmd/chaoslab:", err)
	} else if code, err = withPostgres(context.Background(), m.Run); err != nil {
		fmt.Fprintln(os.Stderr, "không dựng được PostgreSQL cho test (Docker có đang chạy không?):", err)
		code = 1
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

// binary là lệnh chaoslab thật. Order, relay và worker chạy bằng nó trong tiến trình riêng,
// vì lab phải giết được chúng.
var binary string

func buildBinary(dir string) error {
	binary = filepath.Join(dir, "chaoslab")
	args := []string{"build", "-o", binary}
	if info, ok := debug.ReadBuildInfo(); ok && slices.Contains(info.Settings, debug.BuildSetting{Key: "-race", Value: "true"}) {
		args = append(args, "-race")
	}
	cmd := exec.Command("go", append(args, "chaoslab/cmd/chaoslab")...)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

const template = "lab_template"

func withPostgres(ctx context.Context, tests func() int) (code int, err error) {
	c, err := postgres.Run(ctx, "postgres:18.7-alpine", postgres.BasicWaitStrategies(),
		testcontainers.WithCmd("postgres", "-c", "fsync=off", "-c", "max_connections=500"))
	defer testcontainers.TerminateContainer(c)
	if err != nil {
		return 0, err
	}
	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return 0, err
	}
	if admin, err = pgxpool.New(ctx, url); err != nil {
		return 0, err
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+template); err != nil {
		return 0, err
	}
	pool, err := pgxpool.New(ctx, databaseURL(template))
	if err != nil {
		return 0, err
	}
	err = db.Migrate(ctx, pool)
	pool.Close() // phải ngắt hết kết nối thì mới dùng làm template được
	if err != nil {
		return 0, err
	}
	return tests(), nil
}

func databaseURL(name string) string {
	c := admin.Config().ConnConfig
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", c.User, c.Password, c.Host, c.Port, name)
}

// newDatabase tạo một database riêng cho mỗi test. Các ca chạy song song không được dùng
// chung: relay đọc cả bảng outbox, nên sẽ gửi hộ message của ca khác.
func newDatabase(t *testing.T) (url string, pool *pgxpool.Pool) {
	t.Helper()
	if testing.Short() {
		t.Skip("cần Docker")
	}
	name := "lab_" + strings.ToLower(rand.Text())
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+name+" TEMPLATE "+template); err != nil {
		t.Fatal(err)
	}
	url = databaseURL(name)
	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return url, pool
}

// newEnv dựng hệ thống giống compose.yaml nhưng trong tiến trình test, kể cả một Toxiproxy
// thật. Mỗi ca có hệ thống riêng nên các ca chạy song song được.
func newEnv(t *testing.T) Env {
	databaseURL, pool := newDatabase(t)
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

	mq, err := natsserver.NewServer(&natsserver.Options{
		Host: "127.0.0.1", Port: -1, JetStream: true, StoreDir: t.TempDir(), NoLog: true, NoSigs: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	mq.Start()
	t.Cleanup(func() { mq.Shutdown(); mq.WaitForShutdown() })
	if !mq.ReadyForConnections(10 * time.Second) {
		t.Fatal("NATS không khởi động được")
	}
	addr := freeAddr(t)
	// Timeout dài hơn mặc định 300 ms: hàng chục tiến trình cùng khởi động có thể làm một
	// request bình thường chậm hơn thế, và order sẽ thử lại dù lab không gây lỗi gì.
	keepRunning(t, "order", "DATABASE_URL="+databaseURL, "LISTEN_ADDR="+addr, "NATS_URL="+mq.ClientURL(),
		"PAYMENT_URL=http://"+proxy.Listen, "PAYMENT_TIMEOUT=1s")
	keepRunning(t, "relay", "DATABASE_URL="+databaseURL, "NATS_URL="+mq.ClientURL())
	keepRunning(t, "worker", "DATABASE_URL="+databaseURL, "NATS_URL="+mq.ClientURL(), "PAYMENT_URL="+pay.URL)
	return Env{Pool: pool, OrderURL: "http://" + addr, Toxiproxy: client}
}

// keepRunning chạy một service và khởi động lại mỗi khi nó chết, cho tới hết test.
func keepRunning(t *testing.T, service string, env ...string) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			cmd := exec.CommandContext(ctx, binary, service)
			cmd.Env = append(os.Environ(), env...)
			cmd.Stderr = os.Stderr
			cmd.Run()
			time.Sleep(50 * time.Millisecond)
		}
	}()
	t.Cleanup(func() { cancel(); <-done })
}

var nextPort atomic.Int32

// freeAddr chọn cổng cố định cho order, vì nó phải mở lại đúng cổng đó sau khi chết. Dùng dải
// dưới 32768 để hệ điều hành không cấp trùng cho một kết nối đi ra trong lúc cổng đang đóng.
//
// Cổng của order lúc mở lúc đóng nên không tự giữ chỗ được. Cổng cách nó 10000 thì mở suốt
// test, để bộ test khác đang chạy trên cùng máy biết mà chọn cổng khác.
func freeAddr(t *testing.T) string {
	for range 10000 {
		port := 12000 + nextPort.Add(1)%10000
		guard, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port+10000))
		if err != nil {
			continue
		}
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			guard.Close()
			continue
		}
		ln.Close()
		t.Cleanup(func() { guard.Close() })
		return addr
	}
	t.Fatal("không còn cổng trống")
	return ""
}

func TestLabs(t *testing.T) {
	if testing.Short() {
		t.Skip("cần Docker")
	}
	for _, lab := range Labs {
		results := make([]Result, len(lab.Cases))
		t.Cleanup(func() { // chạy sau khi mọi ca song song đã xong
			var b strings.Builder
			WriteReport(&b, results)
			t.Log("\n" + lab.Title + "\n" + b.String())
		})
		for i, c := range lab.Cases {
			t.Run(lab.ID+"/"+c.ID, func(t *testing.T) {
				t.Parallel()
				got, err := Run(t.Context(), newEnv(t), lab, c)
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
}

// Nhiều người đợi hơn số kết nối trong pool: vẫn phải lần lượt từng người và không đứng im.
func TestExclusive(t *testing.T) {
	_, pool := newDatabase(t)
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
	_, pool := newDatabase(t)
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

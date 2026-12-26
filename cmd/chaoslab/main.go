// Lệnh chaoslab gồm mọi tiến trình của lab trong một binary. Mỗi service vẫn chạy
// trong container riêng với lệnh con riêng; xem compose.yaml.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
	"github.com/jackc/pgx/v5/pgxpool"

	"chaoslab/internal/db"
	"chaoslab/internal/fakepay"
	"chaoslab/internal/order"
	"chaoslab/internal/runlog"
	"chaoslab/internal/scenario"
)

const usage = `cách dùng: chaoslab <lệnh>

  run double-charge   chạy lab trừ tiền nhiều lần
  migrate             tạo bảng trong database
  order, fakepay      chạy một service`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := command(ctx, strings.Join(os.Args[1:], " ")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func command(ctx context.Context, name string) error {
	commands := map[string]struct {
		run func(context.Context, *pgxpool.Pool) error
		env []string
	}{
		"migrate":           {db.Migrate, nil},
		"order":             {serveOrder, []string{"PAYMENT_URL"}},
		"fakepay":           {serveFakepay, nil},
		"run double-charge": {runDoubleCharge, []string{"ORDER_URL", "TOXIPROXY_URL"}},
	}
	c, ok := commands[name]
	if !ok {
		return errors.New(usage)
	}
	for _, key := range append(c.env, "DATABASE_URL") {
		if os.Getenv(key) == "" {
			return fmt.Errorf("thiếu biến môi trường %s", key)
		}
	}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil { // mở sẵn kết nối để request đầu tiên không bị chậm
		return err
	}
	return c.run(ctx, pool)
}

func serveOrder(ctx context.Context, pool *pgxpool.Pool) error {
	log := runlog.Postgres{Pool: pool}
	return serve(ctx, "POST /orders", order.Service{
		Pool: pool, Log: log, Payment: order.NewPayment(os.Getenv("PAYMENT_URL"), log),
	})
}

func serveFakepay(ctx context.Context, pool *pgxpool.Pool) error {
	return serve(ctx, "POST /charges", fakepay.Server{
		Ledger: fakepay.PostgresLedger{Pool: pool}, Log: runlog.Postgres{Pool: pool},
	})
}

// serve chạy một service ở cổng 8080 cho tới khi container bị dừng.
func serve(ctx context.Context, pattern string, h http.Handler) error {
	mux := http.NewServeMux()
	mux.Handle(pattern, h)
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	srv := &http.Server{Addr: ":8080", Handler: mux}

	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stopped <- srv.Shutdown(grace)
	}()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-stopped
}

func runDoubleCharge(ctx context.Context, pool *pgxpool.Pool) error {
	// Lỗi được tiêm lên proxy dùng chung, nên hai lần chạy cùng lúc sẽ làm hỏng kết quả của nhau.
	// Khóa tự nhả khi kết nối đóng, kể cả lúc tiến trình bị giết.
	lock, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer lock.Release()
	var ok bool
	if err := lock.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext('chaoslab'))`).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("đang có một lần chạy lab khác, đợi nó xong rồi thử lại")
	}

	env := scenario.Env{
		Pool:      pool,
		OrderURL:  os.Getenv("ORDER_URL"),
		Toxiproxy: toxiproxy.NewClient(os.Getenv("TOXIPROXY_URL")),
	}
	fmt.Println("Khách đặt đúng một đơn 250.000đ. Cổng thanh toán trừ tiền ngay nhưng trả lời trễ.")
	fmt.Println()
	var results []scenario.Result
	var broken error
	for _, c := range scenario.DoubleChargeCases {
		r, err := scenario.DoubleCharge(ctx, env, c)
		if err != nil {
			return fmt.Errorf("ca %q: %w", c.Name, err)
		}
		results = append(results, r)
		broken = errors.Join(broken, r.AsExpected())
	}
	if err := scenario.WriteReport(os.Stdout, results); err != nil {
		return err
	}
	if broken != nil {
		return fmt.Errorf("\nLab không cho ra kết quả như dự kiến:\n%w", broken)
	}
	return nil
}

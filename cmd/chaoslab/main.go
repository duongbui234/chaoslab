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
	"syscall"
	"time"

	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"chaoslab/internal/db"
	"chaoslab/internal/fakepay"
	"chaoslab/internal/order"
	"chaoslab/internal/runlog"
	"chaoslab/internal/scenario"
	"chaoslab/internal/web"
)

const usage = `cách dùng: chaoslab <lệnh>

  web                 giao diện web của lab
  run                 chạy mọi lab trong terminal
  run <lab>           chạy một lab: double-charge, worker-crash
  migrate             tạo bảng trong database
  order, worker,
  fakepay             chạy một service`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := command(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func command(ctx context.Context, args []string) error {
	labs := scenario.Labs
	if len(args) == 2 && args[0] == "run" {
		lab, ok := scenario.Find(args[1])
		if !ok {
			return fmt.Errorf("không có lab nào tên %s", args[1])
		}
		labs, args = []scenario.Lab{lab}, args[:1]
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	commands := map[string]struct {
		run func(context.Context, *pgxpool.Pool) error
		env []string
	}{
		"migrate": {db.Migrate, nil},
		"order":   {serveOrder, []string{"PAYMENT_URL", "NATS_URL"}},
		"worker":  {runWorker, []string{"PAYMENT_URL", "NATS_URL"}},
		"fakepay": {serveFakepay, nil},
		"web":     {serveWeb, []string{"ORDER_URL", "TOXIPROXY_URL", "WEB_DIR"}},
		"run": {func(ctx context.Context, pool *pgxpool.Pool) error { return runLabs(ctx, pool, labs) },
			[]string{"ORDER_URL", "TOXIPROXY_URL"}},
	}
	c, ok := commands[args[0]]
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
	nc, err := nats.Connect(os.Getenv("NATS_URL"))
	if err != nil {
		return err
	}
	defer nc.Close()
	queue, err := order.OpenQueue(ctx, nc)
	if err != nil {
		return err
	}
	log := runlog.Postgres{Pool: pool}
	return serve(ctx, "/", order.Service{
		Pool: pool, Log: log, Queue: queue, Payment: order.NewPayment(os.Getenv("PAYMENT_URL"), log),
	}.Handler())
}

func runWorker(ctx context.Context, pool *pgxpool.Pool) error {
	nc, err := nats.Connect(os.Getenv("NATS_URL"))
	if err != nil {
		return err
	}
	defer nc.Close()
	queue, err := order.OpenQueue(ctx, nc)
	if err != nil {
		return err
	}
	return order.NewWorker(pool, os.Getenv("PAYMENT_URL")).Run(ctx, queue)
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

func newEnv(pool *pgxpool.Pool) scenario.Env {
	return scenario.Env{
		Pool:      pool,
		OrderURL:  os.Getenv("ORDER_URL"),
		Toxiproxy: toxiproxy.NewClient(os.Getenv("TOXIPROXY_URL")),
	}
}

func serveWeb(ctx context.Context, pool *pgxpool.Pool) error {
	env := newEnv(pool)
	run := func(ctx context.Context, lab scenario.Lab, c scenario.Case) (res scenario.Result, err error) {
		err = scenario.Exclusive(ctx, pool, func() error {
			res, err = scenario.Run(ctx, env, lab, c)
			return err
		})
		return res, err
	}
	return serve(ctx, "/", web.New(os.DirFS(os.Getenv("WEB_DIR")), run))
}

func runLabs(ctx context.Context, pool *pgxpool.Pool, labs []scenario.Lab) error {
	env := newEnv(pool)
	var broken error
	for _, lab := range labs {
		fmt.Printf("%s\n%s\n\n", lab.Title, lab.Intro)
		var results []scenario.Result
		err := scenario.Exclusive(ctx, pool, func() error {
			for _, c := range lab.Cases {
				r, err := scenario.Run(ctx, env, lab, c)
				if err != nil {
					return fmt.Errorf("lab %s, ca %q: %w", lab.ID, c.Name, err)
				}
				results = append(results, r)
				broken = errors.Join(broken, r.AsExpected())
			}
			return nil
		})
		if err != nil {
			return err
		}
		if err := scenario.WriteReport(os.Stdout, results); err != nil {
			return err
		}
		fmt.Println()
	}
	if broken != nil {
		return fmt.Errorf("Lab không cho ra kết quả như dự kiến:\n%w", broken)
	}
	return nil
}

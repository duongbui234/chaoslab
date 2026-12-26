// Lệnh chaoslab gồm mọi tiến trình của lab trong một binary. Mỗi service vẫn chạy
// trong container riêng với lệnh con riêng; xem compose.yaml.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"chaoslab/internal/db"
	"chaoslab/internal/fakepay"
	"chaoslab/internal/order"
	"chaoslab/internal/runlog"
	"chaoslab/internal/scenario"
	"chaoslab/internal/tracing"
	"chaoslab/internal/web"
)

const usage = `cách dùng: chaoslab <lệnh>

  web                 giao diện web của lab
  run                 chạy mọi lab trong terminal
  run <lab>           chạy một lab: double-charge, worker-crash, lost-message
  record              chạy mọi lab, in kết quả dạng JSON cho trang phát lại
  migrate             tạo bảng trong database
  order, relay,
  worker, fakepay     chạy một service`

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
		"relay":   {runRelay, []string{"NATS_URL"}},
		"worker":  {runWorker, []string{"PAYMENT_URL", "NATS_URL"}},
		"fakepay": {serveFakepay, nil},
		"web":     {serveWeb, []string{"ORDER_URL", "TOXIPROXY_URL", "WEB_DIR"}},
		"record":  {record, []string{"ORDER_URL", "TOXIPROXY_URL"}},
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
	flush, err := tracing.Setup(ctx, args[0], args[0] == "web")
	if err != nil {
		return err
	}
	defer flush()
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

func openQueue(ctx context.Context) (*nats.Conn, jetstream.JetStream, error) {
	nc, err := nats.Connect(os.Getenv("NATS_URL"))
	if err != nil {
		return nil, nil, err
	}
	queue, err := order.OpenQueue(ctx, nc)
	return nc, queue, err
}

func serveOrder(ctx context.Context, pool *pgxpool.Pool) error {
	nc, queue, err := openQueue(ctx)
	if err != nil {
		return err
	}
	defer nc.Close()
	log := runlog.Postgres{Pool: pool}
	pay := order.NewPayment(os.Getenv("PAYMENT_URL"), log)
	if v := os.Getenv("PAYMENT_TIMEOUT"); v != "" {
		if pay.Timeout, err = time.ParseDuration(v); err != nil {
			return err
		}
	}
	return serve(ctx, "/", order.Service{
		Pool: pool, Log: log, Queue: queue, Payment: pay,
	}.Handler(), func() error { return log.ReportRestart(ctx, "order") })
}

func runRelay(ctx context.Context, pool *pgxpool.Pool) error {
	nc, queue, err := openQueue(ctx)
	if err != nil {
		return err
	}
	defer nc.Close()
	log := runlog.Postgres{Pool: pool}
	if err := log.ReportRestart(ctx, "relay"); err != nil {
		return err
	}
	return order.Relay{Pool: pool, Queue: queue, Log: log}.Run(ctx)
}

func runWorker(ctx context.Context, pool *pgxpool.Pool) error {
	nc, queue, err := openQueue(ctx)
	if err != nil {
		return err
	}
	defer nc.Close()
	if err := (runlog.Postgres{Pool: pool}).ReportRestart(ctx, "worker"); err != nil {
		return err
	}
	return order.NewWorker(pool, os.Getenv("PAYMENT_URL")).Run(ctx, queue)
}

func serveFakepay(ctx context.Context, pool *pgxpool.Pool) error {
	return serve(ctx, "POST /charges", fakepay.Server{
		Ledger: fakepay.PostgresLedger{Pool: pool}, Log: runlog.Postgres{Pool: pool},
	}, nil)
}

// serve chạy một service cho tới khi container bị dừng. ready được gọi khi cổng đã mở.
func serve(ctx context.Context, pattern string, h http.Handler, ready func() error) error {
	mux := http.NewServeMux()
	mux.Handle(pattern, h)
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	srv := &http.Server{Handler: otelhttp.NewHandler(mux, "", otelhttp.WithSpanNameFormatter(
		func(_ string, r *http.Request) string { return r.Method + " " + r.URL.Path }))}

	ln, err := net.Listen("tcp", cmp.Or(os.Getenv("LISTEN_ADDR"), ":8080"))
	if err != nil {
		return err
	}
	if ready != nil {
		if err := ready(); err != nil {
			return err
		}
	}
	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stopped <- srv.Shutdown(grace)
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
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
	return serve(ctx, "/", web.New(os.DirFS(os.Getenv("WEB_DIR")), os.Getenv("JAEGER_UI_URL"), run), nil)
}

// runLab chạy mọi ca của một lab. broken khác nil nghĩa là chạy được nhưng ra kết quả khác
// với điều lab hứa.
func runLab(ctx context.Context, pool *pgxpool.Pool, lab scenario.Lab) (results []scenario.Result, broken, err error) {
	env := newEnv(pool)
	err = scenario.Exclusive(ctx, pool, func() error {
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
	return results, broken, err
}

func runLabs(ctx context.Context, pool *pgxpool.Pool, labs []scenario.Lab) error {
	var allBroken error
	for _, lab := range labs {
		fmt.Printf("%s\n%s\n\n", lab.Title, lab.Intro)
		results, broken, err := runLab(ctx, pool, lab)
		if err != nil {
			return err
		}
		allBroken = errors.Join(allBroken, broken)
		if err := scenario.WriteReport(os.Stdout, results); err != nil {
			return err
		}
		fmt.Println()
	}
	if allBroken != nil {
		return fmt.Errorf("Lab không cho ra kết quả như dự kiến:\n%w", allBroken)
	}
	return nil
}

// record chỉ in ra khi mọi ca đều đúng như dự kiến: thà không có bản ghi còn hơn đăng
// lên một bản ghi dạy sai.
func record(ctx context.Context, pool *pgxpool.Pool) error {
	rec := scenario.Recording{RecordedAt: time.Now().UTC(), Runs: map[string]map[string]scenario.Result{}}
	for _, lab := range scenario.Labs {
		results, broken, err := runLab(ctx, pool, lab)
		if err := errors.Join(err, broken); err != nil {
			return err
		}
		rec.Runs[lab.ID] = map[string]scenario.Result{}
		for _, r := range results {
			rec.Runs[lab.ID][r.Case.ID] = r
		}
	}
	return json.NewEncoder(os.Stdout).Encode(rec)
}

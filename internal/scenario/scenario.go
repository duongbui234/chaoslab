// Package scenario chạy các lab từ đầu đến cuối và trả về bằng chứng.
// Test, CLI và web dùng chung các hàm ở đây; chỉ khác nhau ở Env.
package scenario

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"chaoslab/internal/order"
	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

// PaymentProxy là tên proxy nằm trên đường từ order tới fakepay.
const PaymentProxy = "order_to_fakepay"

// Env là hệ thống mà lab chạy trên đó.
type Env struct {
	Pool      *pgxpool.Pool
	OrderURL  string // địa chỉ gốc của order service
	Toxiproxy *toxiproxy.Client
}

// Exclusive đợi tới lượt rồi mới chạy fn. Lỗi được tiêm lên proxy dùng chung, nên hai lần
// chạy cùng lúc (hai tab trình duyệt, hoặc web và CLI) sẽ làm hỏng kết quả của nhau.
//
// Khóa nằm trên một kết nối riêng, không lấy từ pool: nếu những người đang đợi chiếm hết
// pool thì người đang giữ khóa không còn kết nối để làm việc, và tất cả đứng im.
// Khóa tự nhả khi kết nối đóng, kể cả lúc tiến trình bị giết.
func Exclusive(ctx context.Context, pool *pgxpool.Pool, fn func() error) error {
	conn, err := pgx.ConnectConfig(ctx, pool.Config().ConnConfig)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext('chaoslab'))`); err != nil {
		return err
	}
	return fn()
}

// Run đặt đúng một đơn hàng, gây lỗi của ca đó, rồi kiểm tra khách bị trừ tiền mấy lần.
// Lỗi tác động lên cả proxy, nên khi Env được dùng chung thì phải gọi bên trong Exclusive.
func Run(ctx context.Context, env Env, lab Lab, c Case) (res Result, err error) {
	cfg := run.Config{ID: rand.Text(), Idempotent: c.Idempotent, Inbox: c.Inbox, Crash: c.Crash}

	// Lần chạy trước có thể đã bị ngắt giữa chừng và để lại lỗi trên proxy.
	if err := env.Toxiproxy.ResetState(); err != nil {
		return res, fmt.Errorf("reset toxiproxy: %w", err)
	}
	if c.LateResponse {
		defer func() { err = errors.Join(err, env.Toxiproxy.ResetState()) }()
		if err := env.delayPaymentResponse(ctx, cfg); err != nil {
			return res, err
		}
	}
	if err := env.placeOrder(ctx, cfg, lab.path, order.Order{ID: "o-1", Amount: 250_000}); err != nil {
		return res, err
	}
	if err := env.waitSettled(ctx, cfg.ID, lab.settled); err != nil {
		return res, err
	}
	return check(ctx, env.Pool, c, cfg.ID)
}

// delayPaymentResponse làm trễ chiều downstream (fakepay về order): request vẫn tới nơi
// và tiền vẫn bị trừ ngay, chỉ có câu trả lời là tới muộn hơn timeout của order.
func (e Env) delayPaymentResponse(ctx context.Context, cfg run.Config) error {
	_, err := e.Toxiproxy.AddToxic(&toxiproxy.ToxicOptions{
		ProxyName: PaymentProxy, ToxicType: "latency", Stream: "downstream", Toxicity: 1,
		Attributes: toxiproxy.Attributes{"latency": 5000},
	})
	if err != nil {
		return fmt.Errorf("tiêm lỗi: %w", err)
	}
	return runlog.Postgres{Pool: e.Pool}.Append(ctx, runlog.Event{RunID: cfg.ID, Service: "lab", Kind: runlog.FaultInjected})
}

func (e Env) placeOrder(ctx context.Context, cfg run.Config, path string, o order.Order) error {
	body, err := json.Marshal(o)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.OrderURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	cfg.SetHeader(req.Header)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusAccepted {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		return fmt.Errorf("order service trả về %s: %s", res.Status, bytes.TrimSpace(msg))
	}
	return nil
}

// waitSettled đợi hệ thống làm xong mọi việc của lần chạy, dựa vào nhật ký chứ không
// đợi một khoảng thời gian cố định.
func (e Env) waitSettled(ctx context.Context, runID string, settled func([]runlog.Event) bool) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for {
		events, err := runlog.Postgres{Pool: e.Pool}.List(ctx, runID)
		if err != nil {
			return fmt.Errorf("đợi hệ thống lắng xuống: %w", err)
		}
		if settled(events) {
			return nil
		}
		select {
		case <-ctx.Done():
			last := "chưa có sự kiện nào"
			if len(events) > 0 {
				last = "sự kiện cuối là " + events[len(events)-1].Kind
			}
			return fmt.Errorf("hệ thống không lắng xuống, %s: %w", last, ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

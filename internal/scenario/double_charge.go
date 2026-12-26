// Package scenario chạy một lab từ đầu đến cuối và trả về bằng chứng.
// Test và CLI dùng chung các hàm ở đây; chỉ khác nhau ở Env.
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
	OrderURL  string
	Toxiproxy *toxiproxy.Client
}

// Case là một lần chạy: có lỗi hay không, pattern bật hay tắt, và kết quả phải thấy.
type Case struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	LateResponse bool   `json:"lateResponse"`
	Idempotent   bool   `json:"idempotent"`
	Want         Want   `json:"-"`
}

type Want struct {
	Requests, Charges int
	OrderStatus       string
}

var DoubleChargeCases = []Case{
	{
		ID: "control", Name: "đối chứng: không có lỗi",
		Want: Want{Requests: 1, Charges: 1, OrderStatus: order.StatusPaid},
	},
	{
		ID: "off", Name: "trả lời trễ, idempotency tắt", LateResponse: true,
		Want: Want{Requests: 3, Charges: 3, OrderStatus: order.StatusPaymentUnknown},
	},
	{
		ID: "on", Name: "trả lời trễ, idempotency bật", LateResponse: true, Idempotent: true,
		Want: Want{Requests: 3, Charges: 1, OrderStatus: order.StatusPaymentUnknown},
	},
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

// DoubleCharge đặt đúng một đơn hàng rồi kiểm tra khách bị trừ tiền mấy lần.
// Lỗi tác động lên cả proxy, nên khi Env được dùng chung thì phải gọi bên trong Exclusive.
func DoubleCharge(ctx context.Context, env Env, c Case) (res Result, err error) {
	cfg := run.Config{ID: rand.Text(), Idempotent: c.Idempotent}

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
	if err := env.placeOrder(ctx, cfg, order.Order{ID: "o-1", Amount: 250_000}); err != nil {
		return res, err
	}
	if err := waitSettled(ctx, env.Pool, cfg.ID); err != nil {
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

func (e Env) placeOrder(ctx context.Context, cfg run.Config, o order.Order) error {
	body, err := json.Marshal(o)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.OrderURL, bytes.NewReader(body))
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

// waitSettled đợi fakepay xử lý xong mọi lần thử mà order đã gửi. Order bỏ cuộc không có
// nghĩa là fakepay đã xong; đếm sổ quá sớm có thể bỏ sót một lần trừ tiền.
func waitSettled(ctx context.Context, pool *pgxpool.Pool, runID string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		var sent, handled int
		err := pool.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE kind = $2), count(*) FILTER (WHERE kind IN ($3, $4))
			FROM run_events WHERE run_id = $1`,
			runID, runlog.AttemptStarted, runlog.ChargeCreated, runlog.ChargeReplayed).
			Scan(&sent, &handled)
		if err != nil {
			return fmt.Errorf("đợi hệ thống lắng xuống: %w", err)
		}
		if handled == sent {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("hệ thống không lắng xuống: order gửi %d lần, fakepay mới xử lý %d: %w", sent, handled, ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

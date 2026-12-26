// Package runlog là nhật ký sự kiện của các lần chạy lab.
//
// Append phải ghi xong mới trả về, và sự kiện "bắt đầu" phải được ghi TRƯỚC khi làm việc:
// nếu tiến trình chết giữa chừng, dòng đó vẫn còn lại làm bằng chứng.
// Cũng không ghi nhật ký trong transaction nghiệp vụ, vì rollback sẽ xóa nó.
package runlog

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Các loại sự kiện.
const (
	FaultInjected = "fault.injected"
	RunGaveUp     = "run.gave_up" // đợi đủ lâu mà không ai làm gì nữa

	ProcessCrashed = "process.crashed"
	ProcessStarted = "process.started" // sống lại sau khi chết

	OrderCreated        = "order.created"
	OrderPaid           = "order.paid"
	OrderPaymentUnknown = "order.payment_unknown"

	AttemptStarted   = "attempt.started"
	AttemptSucceeded = "attempt.succeeded"
	AttemptTimedOut  = "attempt.timed_out"
	AttemptFailed    = "attempt.failed"

	OutboxSaved      = "outbox.saved"
	OutboxSent       = "outbox.sent" // đã đánh dấu là gửi xong
	MessagePublished = "message.published"
	MessageReceived  = "message.received"
	MessageSkipped   = "message.skipped" // inbox cho biết đã xử lý rồi
	MessageAcked     = "message.acked"

	RequestReceived = "request.received"
	ChargeCreated   = "charge.created"
	ChargeReplayed  = "charge.replayed" // key đã dùng: trả lại kết quả cũ, không trừ tiền
)

type Event struct {
	Seq     int64     `json:"seq"`
	RunID   string    `json:"-"`
	At      time.Time `json:"at"`
	Service string    `json:"service"`
	OrderID string    `json:"orderId,omitempty"` // rỗng nếu là sự kiện của cả lần chạy
	Attempt int       `json:"attempt,omitempty"` // 0 nếu sự kiện không thuộc lần thử nào
	Kind    string    `json:"kind"`
}

type Log interface {
	Append(ctx context.Context, e Event) error
}

// Postgres ghi sự kiện vào bảng run_events. Seq và At do database gán.
type Postgres struct {
	Pool *pgxpool.Pool
}

func (l Postgres) Append(ctx context.Context, e Event) error {
	_, err := l.Pool.Exec(ctx, `
		INSERT INTO run_events (run_id, service, order_id, attempt, kind)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, 0), $5)`,
		e.RunID, e.Service, e.OrderID, e.Attempt, e.Kind)
	return err
}

// ReportRestart ghi vào nhật ký của những lần chạy đã giết service này rằng nó vừa sống lại.
// Giả định mỗi service chỉ có một tiến trình; nếu có nhiều, tiến trình khác khởi động sẽ bị ghi nhầm.
func (l Postgres) ReportRestart(ctx context.Context, service string) error {
	_, err := l.Pool.Exec(ctx, `
		INSERT INTO run_events (run_id, service, kind)
		SELECT run_id, service, $3 FROM run_events crashed
		WHERE service = $1 AND kind = $2 AND NOT EXISTS (
			SELECT 1 FROM run_events e
			WHERE e.run_id = crashed.run_id AND e.service = $1 AND e.kind = $3)`,
		service, ProcessCrashed, ProcessStarted)
	return err
}

// List trả về mọi sự kiện của một lần chạy, theo thứ tự ghi.
func (l Postgres) List(ctx context.Context, runID string) ([]Event, error) {
	rows, err := l.Pool.Query(ctx, `
		SELECT seq, run_id, at, service, coalesce(order_id, ''), coalesce(attempt, 0), kind
		FROM run_events WHERE run_id = $1 ORDER BY seq`, runID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

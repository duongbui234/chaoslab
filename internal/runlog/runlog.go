// Package runlog là nhật ký sự kiện của một lần chạy lab.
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
	OrderCreated        = "order.created"
	OrderPaid           = "order.paid"
	OrderPaymentUnknown = "order.payment_unknown"

	AttemptStarted   = "attempt.started"
	AttemptSucceeded = "attempt.succeeded"
	AttemptTimedOut  = "attempt.timed_out"
	AttemptFailed    = "attempt.failed"

	RequestReceived = "request.received"
	ChargeCreated   = "charge.created"
	ChargeReplayed  = "charge.replayed" // key đã dùng: trả lại kết quả cũ, không trừ tiền
)

type Event struct {
	Seq     int64
	At      time.Time
	Service string
	OrderID string
	Attempt int // 0 nếu sự kiện không thuộc lần thử nào
	Kind    string
}

type Log interface {
	Append(ctx context.Context, e Event) error
}

// Postgres ghi sự kiện của một lần chạy vào bảng run_events.
type Postgres struct {
	Pool  *pgxpool.Pool
	RunID string
}

func (l Postgres) Append(ctx context.Context, e Event) error {
	_, err := l.Pool.Exec(ctx, `
		INSERT INTO run_events (run_id, service, order_id, attempt, kind)
		VALUES ($1, $2, $3, NULLIF($4, 0), $5)`,
		l.RunID, e.Service, e.OrderID, e.Attempt, e.Kind)
	return err
}

// List trả về mọi sự kiện của lần chạy, theo thứ tự ghi.
func (l Postgres) List(ctx context.Context) ([]Event, error) {
	rows, err := l.Pool.Query(ctx, `
		SELECT seq, at, service, order_id, coalesce(attempt, 0), kind
		FROM run_events WHERE run_id = $1 ORDER BY seq`, l.RunID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

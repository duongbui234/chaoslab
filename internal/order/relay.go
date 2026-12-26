package order

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

// Relay đọc bảng outbox và gửi từng message vào hàng đợi, theo đúng thứ tự.
// Chỉ được chạy một relay: hai relay cùng đọc sẽ gửi trùng và làm đảo thứ tự.
type Relay struct {
	Pool  *pgxpool.Pool
	Queue jetstream.JetStream
	Log   runlog.Log
}

// Run gửi cho tới khi ctx bị hủy. Gặp lỗi thì trả về để tiến trình thoát và được khởi động
// lại, thay vì bỏ qua message lỗi và gửi message sau vượt lên trước.
func (r Relay) Run(ctx context.Context) error {
	for {
		sent, err := r.sendNext(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		if !sent {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
}

func (r Relay) sendNext(ctx context.Context) (sent bool, err error) {
	var id int64
	var orderID string
	var attempt int
	var m message
	err = r.Pool.QueryRow(ctx, `
		UPDATE outbox SET attempts = attempts + 1
		WHERE id = (SELECT id FROM outbox WHERE sent_at IS NULL ORDER BY id LIMIT 1)
		RETURNING id, order_id, attempts, headers, payload`).
		Scan(&id, &orderID, &attempt, &m.header, &m.body)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	cfg, err := run.FromHeader(m.header)
	if err != nil {
		return false, err
	}
	e := runlog.Event{RunID: cfg.ID, Service: "relay", OrderID: orderID, Attempt: attempt}

	if err := publish(ctx, r.Queue, m); err != nil {
		return false, err
	}
	e.Kind = runlog.MessagePublished
	if err := r.Log.Append(ctx, e); err != nil {
		return false, err
	}
	// Chết ở đây thì lần sau sẽ gửi lại message này. Đánh dấu trước rồi mới gửi thì không
	// trùng nữa, nhưng chết ở giữa sẽ mất hẳn message. Thà thừa còn hơn thiếu.
	if err := crashIf(ctx, r.Log, cfg, run.CrashAfterPublish, e); err != nil {
		return false, err
	}
	if _, err := r.Pool.Exec(ctx, `UPDATE outbox SET sent_at = now() WHERE id = $1`, id); err != nil {
		return false, err
	}
	e.Kind = runlog.OutboxSent
	return true, r.Log.Append(ctx, e)
}

package order

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

// Worker lấy đơn từ hàng đợi, trừ tiền, rồi đánh dấu đơn đã thanh toán.
type Worker struct {
	Pool    *pgxpool.Pool
	Payment Payment
	Log     runlog.Log
}

func NewWorker(pool *pgxpool.Pool, paymentURL string) Worker {
	log := runlog.Postgres{Pool: pool}
	pay := NewPayment(paymentURL, log)
	pay.Timeout = time.Second // không vội: thử lại là việc của hàng đợi
	return Worker{Pool: pool, Payment: pay, Log: log}
}

// Run xử lý từng message một cho tới khi ctx bị hủy. Mất kết nối tới NATS thì trả lỗi
// để tiến trình thoát và được khởi động lại.
func (w Worker) Run(ctx context.Context, js jetstream.JetStream) error {
	consumer, err := js.CreateOrUpdateConsumer(ctx, streamName, jetstream.ConsumerConfig{
		Durable:    consumerName,
		AckPolicy:  jetstream.AckExplicitPolicy,
		AckWait:    ackWait,
		MaxDeliver: maxDeliver,
	})
	if err != nil {
		return err
	}
	for ctx.Err() == nil {
		// Lấy đúng một message mỗi lần. Consume() mặc định lấy trước tới 500 message;
		// chúng hết hạn ack trong lúc xếp hàng và bị giao lại dù không có lỗi nào.
		msg, err := next(ctx, consumer)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, nats.ErrTimeout) || errors.Is(err, jetstream.ErrNoMessages) {
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := w.deliver(ctx, msg); err != nil {
			slog.Error("xử lý message thất bại, sẽ thử lại", "err", err)
			msg.NakWithDelay(time.Second)
		}
	}
	return nil
}

func next(ctx context.Context, c jetstream.Consumer) (jetstream.Msg, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.Next(jetstream.FetchContext(ctx))
}

func (w Worker) deliver(ctx context.Context, msg jetstream.Msg) error {
	ctx, cancel := context.WithTimeout(ctx, ackWait*3/4) // phải xong trước khi NATS giao lại
	defer cancel()

	header := http.Header(msg.Headers())
	var o Order
	cfg, err := run.FromHeader(header)
	if err == nil {
		err = json.Unmarshal(msg.Data(), &o)
	}
	if err != nil {
		return errors.Join(err, msg.Term()) // message hỏng thì giao lại bao nhiêu lần cũng hỏng
	}
	meta, err := msg.Metadata()
	if err != nil {
		return err
	}
	d := delivery{cfg: cfg, order: o, id: header.Get(messageIDHeader), attempt: int(meta.NumDelivered)}

	// Nếu tiến trình bị giết trong handle, span này không bao giờ được gửi đi.
	ctx, span := tracer.Start(otel.GetTextMapPropagator().Extract(ctx, propagation.HeaderCarrier(header)), "process "+subject,
		trace.WithSpanKind(trace.SpanKindConsumer), trace.WithAttributes(attribute.Int("chaoslab.delivery.attempt", d.attempt)))
	defer span.End()
	if err := w.handle(ctx, d); err != nil {
		span.RecordError(err)
		return err
	}
	if err := msg.DoubleAck(ctx); err != nil { // chờ NATS xác nhận đã nhận được ack
		return err
	}
	return w.log(ctx, d, runlog.MessageAcked)
}

// delivery là một lần NATS giao message cho worker.
type delivery struct {
	cfg     run.Config
	order   Order
	id      string // không đổi, dù NATS giao lại hay relay gửi lại
	attempt int    // 1 là lần giao đầu tiên
}

func (w Worker) handle(ctx context.Context, d delivery) error {
	if err := w.log(ctx, d, runlog.MessageReceived); err != nil {
		return err
	}
	if d.cfg.Inbox {
		var done bool
		err := w.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM inbox WHERE run_id = $1 AND message_id = $2)`,
			d.cfg.ID, d.id).Scan(&done)
		if err != nil {
			return err
		}
		if done {
			return w.log(ctx, d, runlog.MessageSkipped)
		}
	}

	// Không thể đưa việc này vào transaction bên dưới: tiền nằm ở một công ty khác.
	if err := w.Payment.Send(ctx, d.cfg, d.order); err != nil {
		return err
	}
	if err := crashIf(ctx, w.Log, d.cfg, run.CrashAfterCharge, d.event("")); err != nil {
		return err
	}

	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if d.cfg.Inbox {
			_, err := tx.Exec(ctx, `INSERT INTO inbox (run_id, message_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
				d.cfg.ID, d.id)
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE orders SET status = $3 WHERE run_id = $1 AND id = $2`,
			d.cfg.ID, d.order.ID, StatusPaid)
		return err
	})
	if err != nil {
		return err
	}
	if err := w.log(ctx, d, runlog.OrderPaid); err != nil {
		return err
	}
	return crashIf(ctx, w.Log, d.cfg, run.CrashAfterCommit, d.event(""))
}

func (d delivery) event(kind string) runlog.Event {
	return runlog.Event{RunID: d.cfg.ID, Service: "worker", OrderID: d.order.ID, Attempt: d.attempt, Kind: kind}
}

func (w Worker) log(ctx context.Context, d delivery, kind string) error {
	return w.Log.Append(ctx, d.event(kind))
}

// Package order nhận đơn hàng và gọi cổng thanh toán.
package order

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

const (
	StatusPending        = "pending"
	StatusPaid           = "paid"
	StatusPaymentUnknown = "payment_unknown" // không phải "failed": có thể tiền đã bị trừ
)

type Order struct {
	ID     string `json:"id"`
	Amount int64  `json:"amount"` // đồng
}

type Service struct {
	Pool    *pgxpool.Pool
	Payment Payment
	Queue   jetstream.JetStream
	Log     runlog.Log
}

// Handler có hai cách đặt hàng: thanh toán ngay trong request, hoặc giao cho worker.
func (s Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", accept(s.Place))
	mux.HandleFunc("POST /queued-orders", accept(s.Enqueue))
	return mux
}

// accept đọc đơn hàng từ request rồi giao cho place. 201 là đã xong; 202 là đã nhận đơn
// nhưng chưa biết thanh toán có thành công không.
func accept(place func(context.Context, run.Config, Order) (paid bool, err error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, err := run.FromHeader(r.Header)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var o Order
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil || o.ID == "" || o.Amount <= 0 {
			http.Error(w, "cần id và amount > 0", http.StatusBadRequest)
			return
		}
		paid, err := place(r.Context(), cfg, o)
		switch {
		case err != nil:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		case paid:
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusAccepted)
		}
	}
}

// Enqueue lưu đơn rồi gửi vào hàng đợi cho worker thanh toán.
//
// Hai việc này không nằm chung transaction được: nếu tiến trình chết ở giữa, đơn sẽ
// kẹt ở pending mãi mãi. Cách sửa là outbox, để dành cho lab sau.
func (s Service) Enqueue(ctx context.Context, cfg run.Config, o Order) (paid bool, err error) {
	if err := s.create(ctx, cfg, o); err != nil {
		return false, err
	}
	body, err := json.Marshal(o)
	if err != nil {
		return false, err
	}
	msg := &nats.Msg{Subject: subject, Data: body, Header: nats.Header{}}
	cfg.SetHeader(http.Header(msg.Header))
	if _, err := s.Queue.PublishMsg(ctx, msg, jetstream.WithMsgID(cfg.ID+"/"+o.ID)); err != nil {
		return false, err
	}
	return false, s.log(ctx, cfg, o, runlog.MessagePublished)
}

func (s Service) create(ctx context.Context, cfg run.Config, o Order) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO orders (run_id, id, amount, status) VALUES ($1, $2, $3, $4)`,
		cfg.ID, o.ID, o.Amount, StatusPending)
	if err != nil {
		return err
	}
	return s.log(ctx, cfg, o, runlog.OrderCreated)
}

// Place lưu đơn rồi thanh toán. Đơn được commit trước khi gọi cổng thanh toán,
// nên dù chuyện gì xảy ra sau đó thì vẫn còn dấu vết để đối soát.
// Trả về paid = false mà không có lỗi nếu đơn dừng ở payment_unknown.
func (s Service) Place(ctx context.Context, cfg run.Config, o Order) (paid bool, err error) {
	if err := s.create(ctx, cfg, o); err != nil {
		return false, err
	}

	payErr := s.Payment.Charge(ctx, cfg, o)
	status, kind := StatusPaid, runlog.OrderPaid
	if payErr != nil {
		status, kind = StatusPaymentUnknown, runlog.OrderPaymentUnknown
	}

	// Tiền có thể đã đi, nên phải lưu kết quả kể cả khi người gọi đã bỏ cuộc.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err = s.Pool.Exec(ctx, `UPDATE orders SET status = $3 WHERE run_id = $1 AND id = $2`,
		cfg.ID, o.ID, status)
	if err != nil {
		return false, err
	}
	if err := s.log(ctx, cfg, o, kind); err != nil {
		return false, err
	}
	if errors.Is(payErr, ErrUnconfirmed) {
		return false, nil
	}
	return payErr == nil, payErr
}

func (s Service) log(ctx context.Context, cfg run.Config, o Order, kind string) error {
	return s.Log.Append(ctx, runlog.Event{RunID: cfg.ID, Service: "order", OrderID: o.ID, Kind: kind})
}

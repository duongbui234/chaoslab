// Package order nhận đơn hàng và gọi cổng thanh toán.
package order

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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
	Log     runlog.Log
}

// ServeHTTP nhận một đơn hàng. 201 là đã thanh toán; 202 là đã nhận đơn
// nhưng chưa biết thanh toán có thành công không.
func (s Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	switch err := s.Place(r.Context(), cfg, o); {
	case err == nil:
		w.WriteHeader(http.StatusCreated)
	case errors.Is(err, ErrUnconfirmed):
		w.WriteHeader(http.StatusAccepted)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// Place lưu đơn rồi thanh toán. Đơn được commit trước khi gọi cổng thanh toán,
// nên dù chuyện gì xảy ra sau đó thì vẫn còn dấu vết để đối soát.
// Trả về ErrUnconfirmed nếu đơn dừng ở payment_unknown.
func (s Service) Place(ctx context.Context, cfg run.Config, o Order) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO orders (run_id, id, amount, status) VALUES ($1, $2, $3, $4)`,
		cfg.ID, o.ID, o.Amount, StatusPending)
	if err != nil {
		return err
	}
	if err := s.log(ctx, cfg, o, runlog.OrderCreated); err != nil {
		return err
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
		return err
	}
	if err := s.log(ctx, cfg, o, kind); err != nil {
		return err
	}
	return payErr
}

func (s Service) log(ctx context.Context, cfg run.Config, o Order, kind string) error {
	return s.Log.Append(ctx, runlog.Event{RunID: cfg.ID, Service: "order", OrderID: o.ID, Kind: kind})
}

// Package order nhận đơn hàng và gọi cổng thanh toán.
package order

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"chaoslab/internal/runlog"
)

const (
	StatusPending        = "pending"
	StatusPaid           = "paid"
	StatusPaymentUnknown = "payment_unknown" // không phải "failed": có thể tiền đã bị trừ
)

type Order struct {
	ID     string
	Amount int64 // đồng
}

type Service struct {
	Pool    *pgxpool.Pool
	RunID   string
	Payment Payment
	Log     runlog.Log
}

// Place lưu đơn rồi thanh toán. Đơn được commit trước khi gọi cổng thanh toán,
// nên dù chuyện gì xảy ra sau đó thì vẫn còn dấu vết để đối soát.
// Trả về ErrUnconfirmed nếu đơn dừng ở payment_unknown.
func (s Service) Place(ctx context.Context, o Order) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO orders (run_id, id, amount, status) VALUES ($1, $2, $3, $4)`,
		s.RunID, o.ID, o.Amount, StatusPending)
	if err != nil {
		return err
	}
	if err := s.log(ctx, o, runlog.OrderCreated); err != nil {
		return err
	}

	payErr := s.Payment.Charge(ctx, o)
	status, kind := StatusPaid, runlog.OrderPaid
	if payErr != nil {
		status, kind = StatusPaymentUnknown, runlog.OrderPaymentUnknown
	}

	// Tiền có thể đã đi, nên phải lưu kết quả kể cả khi người gọi đã bỏ cuộc.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err = s.Pool.Exec(ctx, `UPDATE orders SET status = $3 WHERE run_id = $1 AND id = $2`,
		s.RunID, o.ID, status)
	if err != nil {
		return err
	}
	if err := s.log(ctx, o, kind); err != nil {
		return err
	}
	return payErr
}

func (s Service) log(ctx context.Context, o Order, kind string) error {
	return s.Log.Append(ctx, runlog.Event{Service: "order", OrderID: o.ID, Kind: kind})
}

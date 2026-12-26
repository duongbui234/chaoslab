package order

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

// ErrUnconfirmed nghĩa là đã thử hết số lần mà không lần nào được xác nhận.
// Nó KHÔNG có nghĩa là chưa trừ tiền: timeout không cho biết phía kia đã làm hay chưa.
var ErrUnconfirmed = errors.New("cổng thanh toán không xác nhận")

// Payment gọi cổng thanh toán và thử lại khi không nhận được xác nhận.
type Payment struct {
	URL      string
	HTTP     *http.Client
	Timeout  time.Duration // cho mỗi lần thử
	Attempts int
	Log      runlog.Log
}

// NewPayment dùng cấu hình thật của order service: thử tối đa 3 lần, mỗi lần chờ 300 ms.
func NewPayment(url string, log runlog.Log) Payment {
	return Payment{
		URL:      url,
		HTTP:     &http.Client{Transport: otelhttp.NewTransport(&http.Transport{})},
		Timeout:  300 * time.Millisecond,
		Attempts: 3,
		Log:      log,
	}
}

// Charge trừ tiền cho một đơn. Mọi lần thử dùng chung một key vì chúng là cùng một ý định;
// tạo key mới cho mỗi lần thử sẽ làm idempotency mất tác dụng.
func (p Payment) Charge(ctx context.Context, cfg run.Config, o Order) error {
	var last error
	for attempt := 1; attempt <= p.Attempts; attempt++ {
		if err := p.log(ctx, cfg, o, attempt, runlog.AttemptStarted); err != nil {
			return err
		}
		last = p.Send(ctx, cfg, o)

		kind := runlog.AttemptSucceeded
		if errors.Is(last, context.DeadlineExceeded) {
			kind = runlog.AttemptTimedOut
		} else if last != nil {
			kind = runlog.AttemptFailed
		}
		if err := p.log(ctx, cfg, o, attempt, kind); err != nil {
			return err
		}
		if last == nil {
			return nil
		}
	}
	return fmt.Errorf("%w sau %d lần thử: %w", ErrUnconfirmed, p.Attempts, last)
}

// Send gọi cổng thanh toán đúng một lần.
func (p Payment) Send(ctx context.Context, cfg run.Config, o Order) error {
	body, err := json.Marshal(map[string]any{"order_id": o.ID, "amount": o.Amount})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "charge-"+o.ID)
	cfg.SetHeader(req.Header)
	res, err := p.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return fmt.Errorf("cổng thanh toán trả về %s", res.Status)
	}
	return nil
}

func (p Payment) log(ctx context.Context, cfg run.Config, o Order, attempt int, kind string) error {
	return p.Log.Append(ctx, runlog.Event{RunID: cfg.ID, Service: "order", OrderID: o.ID, Attempt: attempt, Kind: kind})
}

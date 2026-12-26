// Package fakepay là cổng thanh toán giả. Nó đóng vai một công ty bên ngoài:
// có sổ riêng, và không tham gia được vào transaction của hệ thống đặt hàng.
package fakepay

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

type Charge struct {
	OrderID string `json:"order_id"`
	Amount  int64  `json:"amount"`
}

// Ledger là sổ ghi các lần trừ tiền.
type Ledger interface {
	// Record ghi một lần trừ tiền. Nếu key khác rỗng và đã có trong sổ của lần chạy này
	// thì không ghi gì và trả về created = false.
	Record(ctx context.Context, runID, key string, c Charge) (created bool, err error)
}

type Server struct {
	Ledger Ledger
	Log    runlog.Log
}

func (s Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cfg, err := run.FromHeader(r.Header)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var c Charge
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil || c.OrderID == "" || c.Amount <= 0 {
		http.Error(w, "cần order_id và amount > 0", http.StatusBadRequest)
		return
	}

	// Không dùng thẳng r.Context(): nó bị hủy khi client ngắt kết nối, kéo theo lệnh commit
	// bị hủy, và lỗi trừ tiền nhiều lần sẽ lúc có lúc không.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()

	created, err := s.charge(ctx, cfg, r.Header.Get("Idempotency-Key"), c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if created {
		w.WriteHeader(http.StatusCreated)
	}
}

func (s Server) charge(ctx context.Context, cfg run.Config, key string, c Charge) (created bool, err error) {
	if err := s.log(ctx, cfg, c, runlog.RequestReceived); err != nil {
		return false, err
	}
	if !cfg.Idempotent {
		key = ""
	}
	created, err = s.Ledger.Record(ctx, cfg.ID, key, c)
	if err != nil {
		return false, err
	}
	kind := runlog.ChargeReplayed
	if created {
		kind = runlog.ChargeCreated
	}
	return created, s.log(ctx, cfg, c, kind)
}

func (s Server) log(ctx context.Context, cfg run.Config, c Charge, kind string) error {
	return s.Log.Append(ctx, runlog.Event{RunID: cfg.ID, Service: "fakepay", OrderID: c.OrderID, Kind: kind})
}

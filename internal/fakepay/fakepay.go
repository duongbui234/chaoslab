// Package fakepay là cổng thanh toán giả. Nó đóng vai một công ty bên ngoài:
// có sổ riêng, và không tham gia được vào transaction của hệ thống đặt hàng.
package fakepay

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"chaoslab/internal/runlog"
)

type Charge struct {
	OrderID string `json:"order_id"`
	Amount  int64  `json:"amount"`
}

// Ledger là sổ ghi các lần trừ tiền.
type Ledger interface {
	// Record ghi một lần trừ tiền. Nếu key khác rỗng và đã có trong sổ
	// thì không ghi gì và trả về created = false.
	Record(ctx context.Context, key string, c Charge) (created bool, err error)
}

type Server struct {
	Ledger Ledger
	Log    runlog.Log

	Idempotent    bool          // công tắc pattern: có tôn trọng Idempotency-Key không
	ResponseDelay time.Duration // lỗi được tiêm: trừ tiền xong mới trả lời trễ
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var c Charge
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil || c.OrderID == "" || c.Amount <= 0 {
		http.Error(w, "cần order_id và amount > 0", http.StatusBadRequest)
		return
	}

	// Không dùng thẳng r.Context(): nó bị hủy khi client ngắt kết nối, kéo theo lệnh commit
	// bị hủy, và lỗi trừ tiền nhiều lần sẽ lúc có lúc không.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()

	created, err := s.charge(ctx, r.Header.Get("Idempotency-Key"), c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Tiền đã đi rồi. Từ đây chỉ còn câu trả lời là chậm.
	select {
	case <-time.After(s.ResponseDelay):
	case <-r.Context().Done(): // client đã bỏ đi, chờ thêm cũng vô ích
		return
	}
	if created {
		w.WriteHeader(http.StatusCreated)
	}
}

func (s *Server) charge(ctx context.Context, key string, c Charge) (created bool, err error) {
	if err := s.log(ctx, c, runlog.RequestReceived); err != nil {
		return false, err
	}
	if !s.Idempotent {
		key = ""
	}
	created, err = s.Ledger.Record(ctx, key, c)
	if err != nil {
		return false, err
	}
	kind := runlog.ChargeReplayed
	if created {
		kind = runlog.ChargeCreated
	}
	return created, s.log(ctx, c, kind)
}

func (s *Server) log(ctx context.Context, c Charge, kind string) error {
	return s.Log.Append(ctx, runlog.Event{Service: "fakepay", OrderID: c.OrderID, Kind: kind})
}

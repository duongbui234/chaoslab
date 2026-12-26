// Package run mô tả một lần chạy lab: mã số, các công tắc pattern, và chỗ một tiến trình sẽ chết.
//
// Cấu hình này đi kèm trong header của từng request và từng message, từ lab tới order,
// relay, worker rồi tới fakepay. Nhờ vậy đổi công tắc không cần khởi động lại container nào,
// và hai lần chạy khác nhau không nhìn thấy cấu hình của nhau.
package run

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type Config struct {
	ID         string     `json:"id"`
	Idempotent bool       `json:"idempotent"` // fakepay có tôn trọng Idempotency-Key không
	Inbox      bool       `json:"inbox"`      // worker có ghi nhớ message đã xử lý không
	Outbox     bool       `json:"outbox"`     // order có ghi message vào cùng transaction với đơn không
	Crash      CrashPoint `json:"crash"`
}

// CrashPoint là chỗ một tiến trình tự giết mình, ở lần thử đầu tiên.
type CrashPoint string

const (
	NoCrash CrashPoint = ""

	// order: đã lưu đơn, chưa gửi message
	CrashBeforePublish CrashPoint = "before_publish"
	// relay: đã gửi message, chưa đánh dấu trong outbox
	CrashAfterPublish CrashPoint = "after_publish"
	// worker: đã trừ tiền, chưa commit
	CrashAfterCharge CrashPoint = "after_charge"
	// worker: đã commit, chưa ack
	CrashAfterCommit CrashPoint = "after_commit"
)

const header = "X-Run-Config"

func (c Config) SetHeader(h http.Header) {
	b, _ := json.Marshal(c) // chỉ có chuỗi và bool nên không thể lỗi
	h.Set(header, string(b))
}

// FromHeader báo lỗi khi thiếu cấu hình thay vì tự chọn mặc định:
// một mặc định âm thầm sẽ làm bảng trước/sau sai mà không ai biết.
func FromHeader(h http.Header) (Config, error) {
	var c Config
	if err := json.Unmarshal([]byte(h.Get(header)), &c); err != nil {
		return c, fmt.Errorf("header %s thiếu hoặc sai: %w", header, err)
	}
	if c.ID == "" {
		return c, fmt.Errorf("header %s thiếu id", header)
	}
	return c, nil
}

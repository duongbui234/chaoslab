// Package run mô tả một lần chạy lab: mã số, các công tắc pattern, và điểm chết của worker.
//
// Cấu hình này đi kèm trong header của từng request và từng message, từ lab tới order,
// worker rồi tới fakepay. Nhờ vậy đổi công tắc không cần khởi động lại container nào,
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
	Crash      CrashPoint `json:"crash"`
}

// CrashPoint là chỗ worker tự giết mình, ở lần giao đầu tiên của message.
type CrashPoint string

const (
	NoCrash          CrashPoint = ""
	CrashAfterCharge CrashPoint = "after_charge" // đã trừ tiền, chưa commit
	CrashAfterCommit CrashPoint = "after_commit" // đã commit, chưa ack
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

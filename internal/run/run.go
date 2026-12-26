// Package run mô tả một lần chạy lab: mã số và các công tắc pattern.
//
// Cấu hình này đi kèm trong header của từng request, từ lab tới order rồi tới fakepay.
// Nhờ vậy bật hay tắt pattern không cần khởi động lại container nào.
package run

import (
	"errors"
	"net/http"
)

type Config struct {
	ID         string
	Idempotent bool // fakepay có tôn trọng Idempotency-Key không
}

const (
	headerID         = "X-Run-ID"
	headerIdempotent = "X-Run-Idempotency"
)

func (c Config) SetHeader(h http.Header) {
	h.Set(headerID, c.ID)
	h.Set(headerIdempotent, map[bool]string{true: "on", false: "off"}[c.Idempotent])
}

// FromHeader báo lỗi khi thiếu công tắc thay vì tự chọn mặc định:
// một mặc định âm thầm sẽ làm bảng trước/sau sai mà không ai biết.
func FromHeader(h http.Header) (Config, error) {
	c := Config{ID: h.Get(headerID), Idempotent: h.Get(headerIdempotent) == "on"}
	if c.ID == "" {
		return c, errors.New("thiếu header " + headerID)
	}
	if v := h.Get(headerIdempotent); v != "on" && v != "off" {
		return c, errors.New("header " + headerIdempotent + " phải là on hoặc off")
	}
	return c, nil
}

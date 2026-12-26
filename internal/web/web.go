// Package web phục vụ giao diện của lab: các file tĩnh do Next.js xuất ra và một API để chạy lab.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"slices"

	"chaoslab/internal/scenario"
)

// RunFunc chạy một ca và trả về bằng chứng.
type RunFunc func(context.Context, scenario.Lab, scenario.Case) (scenario.Result, error)

// New tạo handler. jaegerURL là địa chỉ Jaeger nhìn từ trình duyệt; rỗng thì không có link trace.
func New(files fs.FS, jaegerURL string, run RunFunc) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("POST /api/runs", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Lab  string `json:"lab"`
			Case string `json:"case"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "body không phải JSON hợp lệ", http.StatusBadRequest)
			return
		}
		lab, _ := scenario.Find(body.Lab)
		i := slices.IndexFunc(lab.Cases, func(c scenario.Case) bool { return c.ID == body.Case })
		if i < 0 {
			http.Error(w, fmt.Sprintf("không có ca %q trong lab %q", body.Case, body.Lab), http.StatusBadRequest)
			return
		}
		res, err := run(r.Context(), lab, lab.Cases[i])
		if err == nil {
			err = res.AsExpected() // lab hỏng thì nói là hỏng, đừng dạy sai
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out := struct {
			scenario.Result
			OK       bool   `json:"ok"`
			TraceURL string `json:"traceUrl,omitempty"`
		}{Result: res, OK: res.OK()}
		if res.TraceID != "" && jaegerURL != "" {
			out.TraceURL = jaegerURL + "/trace/" + res.TraceID
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
	// Lab chỉ nghe ở localhost, nhưng trang web khác mở trong cùng trình duyệt vẫn gửi POST tới được.
	return http.NewCrossOriginProtection().Handler(mux)
}

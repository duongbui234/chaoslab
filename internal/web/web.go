// Package web phục vụ giao diện của lab: các file tĩnh do Next.js xuất ra và một API để chạy lab.
package web

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"slices"

	"chaoslab/internal/scenario"
)

// RunFunc chạy một ca và trả về bằng chứng.
type RunFunc func(context.Context, scenario.Case) (scenario.Result, error)

func New(files fs.FS, run RunFunc) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("POST /api/runs", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Case string `json:"case"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "body không phải JSON hợp lệ", http.StatusBadRequest)
			return
		}
		i := slices.IndexFunc(scenario.DoubleChargeCases, func(c scenario.Case) bool { return c.ID == body.Case })
		if i < 0 {
			http.Error(w, "không có ca nào tên "+body.Case, http.StatusBadRequest)
			return
		}
		res, err := run(r.Context(), scenario.DoubleChargeCases[i])
		if err == nil {
			err = res.AsExpected() // lab hỏng thì nói là hỏng, đừng dạy sai
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			scenario.Result
			OK bool `json:"ok"`
		}{res, res.OK()})
	})
	// Lab chỉ nghe ở localhost, nhưng trang web khác mở trong cùng trình duyệt vẫn gửi POST tới được.
	return http.NewCrossOriginProtection().Handler(mux)
}

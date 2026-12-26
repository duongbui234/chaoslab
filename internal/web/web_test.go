package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"chaoslab/internal/scenario"
)

func TestRuns(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("trang chủ")}}
	// Trả về đúng kết quả mong đợi của từng ca, trừ ca "on": giả vờ idempotency bị hỏng.
	h := New(files, "http://jaeger", func(_ context.Context, _ scenario.Lab, c scenario.Case) (scenario.Result, error) {
		res := scenario.Result{Case: c, Requests: c.Want.Requests, Charges: c.Want.Charges, OrderStatus: c.Want.OrderStatus, TraceID: "abc"}
		if c.ID == "on" {
			res.Charges = 3
		}
		return res, nil
	})
	for _, tc := range []struct {
		name, method, path, body, site string
		wantStatus                     int
		wantBody                       string
	}{
		{"trang chủ", "GET", "/", "", "", 200, "trang chủ"},
		{"chạy một ca", "POST", "/api/runs", `{"lab":"double-charge","case":"off"}`, "same-origin", 200, `"charges":3`},
		{"bộ kiểm tra báo sai", "POST", "/api/runs", `{"lab":"double-charge","case":"off"}`, "same-origin", 200, `"ok":false`},
		{"có link tới trace", "POST", "/api/runs", `{"lab":"double-charge","case":"off"}`, "same-origin", 200, `"traceUrl":"http://jaeger/trace/abc"`},
		{"lab hỏng thì báo lỗi", "POST", "/api/runs", `{"lab":"double-charge","case":"on"}`, "same-origin", 500, "charges = 3"},
		{"ca không tồn tại", "POST", "/api/runs", `{"lab":"double-charge","case":"x"}`, "same-origin", 400, "không có ca"},
		{"lab không tồn tại", "POST", "/api/runs", `{"lab":"x","case":"off"}`, "same-origin", 400, "không có ca"},
		{"trang web khác gọi vào", "POST", "/api/runs", `{"lab":"double-charge","case":"off"}`, "cross-site", 403, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Sec-Fetch-Site", tc.site)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.wantStatus || !strings.Contains(w.Body.String(), tc.wantBody) {
				t.Fatalf("%d %s; muốn %d có %q", w.Code, w.Body, tc.wantStatus, tc.wantBody)
			}
			if w.Code == http.StatusOK && w.Header().Get("Content-Type") == "" {
				t.Fatal("thiếu Content-Type")
			}
		})
	}
}

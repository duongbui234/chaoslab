package scenario

import (
	"context"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/jackc/pgx/v5/pgxpool"

	"chaoslab/internal/runlog"
)

// Result là bằng chứng đọc từ database sau khi hệ thống đã lắng xuống.
type Result struct {
	Name        string
	RunID       string
	Requests    int   // số request fakepay nhận được: cho biết lỗi có thật sự xảy ra không
	Charges     int   // số lần khách bị trừ tiền
	Charged     int64 // tổng số tiền đã trừ
	Amount      int64 // số tiền đáng lẽ phải trừ
	OrderStatus string
	Events      []runlog.Event
}

// OK cho biết sổ sách có đúng không: không trừ quá một lần, và đơn đã "paid" thì phải có tiền.
func (r Result) OK() bool {
	return r.Charges <= 1 && (r.OrderStatus != "paid" || r.Charges == 1)
}

// check đọc thẳng các bảng, cố ý không gọi code của order hay fakepay:
// nếu dùng lại code đó thì lỗi trong service cũng thành lỗi trong bộ kiểm tra.
func check(ctx context.Context, pool *pgxpool.Pool, name, runID string) (Result, error) {
	r := Result{Name: name, RunID: runID}
	err := pool.QueryRow(ctx, `
		SELECT o.amount, o.status,
		       (SELECT count(*) FROM ledger l WHERE l.run_id = o.run_id AND l.order_id = o.id),
		       (SELECT coalesce(sum(l.amount), 0)::bigint FROM ledger l WHERE l.run_id = o.run_id AND l.order_id = o.id),
		       (SELECT count(*) FROM run_events e WHERE e.run_id = o.run_id AND e.order_id = o.id AND e.kind = $2)
		FROM orders o WHERE o.run_id = $1`, runID, runlog.RequestReceived).
		Scan(&r.Amount, &r.OrderStatus, &r.Charges, &r.Charged, &r.Requests)
	if err != nil {
		return r, err
	}
	r.Events, err = runlog.Postgres{Pool: pool, RunID: runID}.List(ctx)
	return r, err
}

// WriteTable in bảng so sánh các lần chạy.
func WriteTable(w io.Writer, results []Result) error {
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	fmt.Fprintln(tw, "Ca\tRequest\tLần trừ tiền\tĐã trừ / phải trừ\tTrạng thái đơn\tKết luận")
	for _, r := range results {
		verdict := "đúng"
		if !r.OK() {
			verdict = "SAI"
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d / %d\t%s\t%s\n",
			r.Name, r.Requests, r.Charges, r.Charged, r.Amount, r.OrderStatus, verdict)
	}
	return tw.Flush()
}

// WriteTimeline in các sự kiện của một lần chạy, thời gian tính từ sự kiện đầu tiên.
func WriteTimeline(w io.Writer, r Result) error {
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	for _, e := range r.Events {
		attempt := ""
		if e.Attempt > 0 {
			attempt = fmt.Sprintf("lần %d", e.Attempt)
		}
		fmt.Fprintf(tw, "+%dms\t%s\t%s\t%s\n",
			e.At.Sub(r.Events[0].At).Milliseconds(), e.Service, e.Kind, attempt)
	}
	return tw.Flush()
}

package scenario

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"chaoslab/internal/runlog"
)

// Result là bằng chứng đọc từ database sau khi hệ thống đã lắng xuống.
type Result struct {
	Case        Case           `json:"case"`
	RunID       string         `json:"runId"`
	Requests    int            `json:"requests"` // số request fakepay nhận được
	Crashes     int            `json:"crashes"`  // số tiến trình bị giết
	Charges     int            `json:"charges"`  // số lần khách bị trừ tiền
	Charged     int64          `json:"charged"`  // tổng số tiền đã trừ
	Amount      int64          `json:"amount"`   // số tiền đáng lẽ phải trừ
	OrderStatus string         `json:"orderStatus"`
	Ledger      []LedgerRow    `json:"ledger"`
	Events      []runlog.Event `json:"events"`
	TraceID     string         `json:"-"`                  // rỗng nếu không bật tracing
	TraceURL    string         `json:"traceUrl,omitempty"` // do web điền, vì chỉ nó biết địa chỉ Jaeger
}

// LedgerRow là một dòng trong sổ của fakepay. Key rỗng khi idempotency tắt.
type LedgerRow struct {
	At     time.Time `json:"at"`
	Amount int64     `json:"amount"`
	Key    string    `json:"key"`
}

// OK cho biết sổ sách có đúng không: không trừ quá một lần, đơn đã "paid" thì phải có tiền,
// và không đơn nào còn nằm ở "pending" khi hệ thống đã lắng xuống.
func (r Result) OK() bool {
	return r.Charges <= 1 && (r.OrderStatus != "paid" || r.Charges == 1) && r.OrderStatus != "pending"
}

// MarshalJSON thêm kết luận của bộ kiểm tra, để giao diện không phải tự tính lại.
func (r Result) MarshalJSON() ([]byte, error) {
	type plain Result
	return json.Marshal(struct {
		plain
		OK bool `json:"ok"`
	}{plain(r), r.OK()})
}

// Recording là kết quả của mọi ca trong mọi lab, để trang tĩnh phát lại mà không cần hệ thống.
type Recording struct {
	RecordedAt time.Time                    `json:"recordedAt"`
	Runs       map[string]map[string]Result `json:"runs"` // ID của lab, rồi ID của ca
}

// AsExpected báo lỗi khi lab không cho ra kết quả mà nó hứa. Khác với OK: ca idempotency tắt
// phải ra sổ sách sai, và nếu một ngày nó tự nhiên đúng thì chính lab đang hỏng.
func (r Result) AsExpected() error {
	want := r.Case.Want
	// Kiểm tra lỗi trước: "chỉ trừ một lần" cũng đúng khi lỗi chưa hề xảy ra.
	if r.Requests != want.Requests || r.Crashes != want.Crashes {
		return fmt.Errorf("ca %q: lỗi không xảy ra như dự kiến: requests = %d, crashes = %d; muốn %d, %d",
			r.Case.Name, r.Requests, r.Crashes, want.Requests, want.Crashes)
	}
	if r.Charges != want.Charges || r.OrderStatus != want.OrderStatus {
		return fmt.Errorf("ca %q: charges = %d, status = %s; muốn %d, %s",
			r.Case.Name, r.Charges, r.OrderStatus, want.Charges, want.OrderStatus)
	}
	return nil
}

// check đọc thẳng các bảng, cố ý không gọi code của order hay fakepay:
// nếu dùng lại code đó thì lỗi trong service cũng thành lỗi trong bộ kiểm tra.
func check(ctx context.Context, pool *pgxpool.Pool, c Case, runID string) (Result, error) {
	r := Result{Case: c, RunID: runID}
	err := pool.QueryRow(ctx, `SELECT amount, status FROM orders WHERE run_id = $1`, runID).
		Scan(&r.Amount, &r.OrderStatus)
	if err != nil {
		return r, err
	}
	rows, err := pool.Query(ctx, `
		SELECT created_at, amount, coalesce(idempotency_key, '')
		FROM ledger WHERE run_id = $1 ORDER BY id`, runID)
	if err != nil {
		return r, err
	}
	if r.Ledger, err = pgx.CollectRows(rows, pgx.RowToStructByPos[LedgerRow]); err != nil {
		return r, err
	}
	for _, row := range r.Ledger {
		r.Charges++
		r.Charged += row.Amount
	}
	r.Events, err = runlog.Postgres{Pool: pool}.List(ctx, runID)
	r.Requests = count(r.Events, runlog.RequestReceived)
	r.Crashes = count(r.Events, runlog.ProcessCrashed)
	return r, err
}

// WriteReport in bảng so sánh các ca, rồi timeline của ca đầu tiên có sổ sách sai.
func WriteReport(w io.Writer, results []Result) error {
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	fmt.Fprintln(tw, "Ca\tRequest\tLần trừ tiền\tĐã trừ / phải trừ\tTrạng thái đơn\tSổ sách")
	for _, r := range results {
		verdict := "đúng"
		if !r.OK() {
			verdict = "SAI"
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d / %d\t%s\t%s\n",
			r.Case.Name, r.Requests, r.Charges, r.Charged, r.Amount, r.OrderStatus, verdict)
	}
	for _, r := range results {
		if !r.OK() {
			fmt.Fprintf(tw, "\nTimeline của ca %q:\n", r.Case.Name)
			writeTimeline(tw, r.Events)
			break
		}
	}
	return tw.Flush()
}

// writeTimeline in các sự kiện, thời gian tính từ sự kiện đầu tiên.
func writeTimeline(w io.Writer, events []runlog.Event) {
	for _, e := range events {
		attempt := ""
		if e.Attempt > 0 {
			attempt = fmt.Sprintf("lần %d", e.Attempt)
		}
		fmt.Fprintf(w, "+%dms\t%s\t%s\t%s\n", e.At.Sub(events[0].At).Milliseconds(), e.Service, e.Kind, attempt)
	}
}

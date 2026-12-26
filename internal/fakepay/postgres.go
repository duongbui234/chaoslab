package fakepay

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresLedger là sổ của một lần chạy, lưu trong bảng ledger.
type PostgresLedger struct {
	Pool  *pgxpool.Pool
	RunID string
}

// Record để ràng buộc UNIQUE quyết định ai đến trước. Đừng đổi thành SELECT rồi mới INSERT:
// hai request song song sẽ cùng thấy "chưa có" và cùng trừ tiền.
func (l PostgresLedger) Record(ctx context.Context, key string, c Charge) (bool, error) {
	tag, err := l.Pool.Exec(ctx, `
		INSERT INTO ledger (run_id, order_id, amount, idempotency_key)
		VALUES ($1, $2, $3, NULLIF($4, ''))
		ON CONFLICT (run_id, idempotency_key) DO NOTHING`,
		l.RunID, c.OrderID, c.Amount, key)
	return tag.RowsAffected() == 1, err
}

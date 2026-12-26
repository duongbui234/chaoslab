package order

import (
	"context"
	"fmt"
	"os"

	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

// crashIf giết chính tiến trình này nếu lần chạy yêu cầu chết ở đây. os.Exit không chạy
// defer, không commit, không ack, nên NATS và PostgreSQL thấy y hệt một tiến trình bị kill.
//
// e mô tả ai đang làm việc gì, ở lần thử thứ mấy. Chỉ chết ở lần thử đầu, nếu không tiến
// trình sẽ chết lặp mãi trên cùng một message.
func crashIf(ctx context.Context, log runlog.Log, cfg run.Config, point run.CrashPoint, e runlog.Event) error {
	if cfg.Crash != point || e.Attempt > 1 {
		return nil
	}
	e.RunID, e.Kind = cfg.ID, runlog.ProcessCrashed
	if err := log.Append(ctx, e); err != nil { // ghi trước, vì lát nữa không còn ai để ghi
		return fmt.Errorf("không ghi được sự kiện trước khi chết: %w", err)
	}
	os.Exit(137)
	return nil
}

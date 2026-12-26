import type { Run, Story } from "./run";

// Timeline của một đơn hàng, vẽ tới thời điểm "now" (ms).
export default function Timeline({ run, story, now }: { run: Run; story: Story; now: number }) {
  const span = Math.max(story.end * 1.06, 66); // chừa lề phải; ca không lỗi chỉ dài vài ms
  const left = (ms: number) => `${(ms / span) * 100}%`;
  const width = (from: number, to: number) => `${((Math.min(to, now, span) - from) / span) * 100}%`;
  const step = span > 200 ? 300 : 20;
  const ticks = Array.from({ length: Math.floor(span / step) + 1 }, (_, i) => i * step);
  const handled = story.handled.filter((h) => h.ms <= now);

  return (
    <div className="timeline">
      <div className="lane">
        <h4>Order chờ</h4>
        <div className="track">
          {story.attempts.filter((a) => a.start <= now).map((a) => (
            <div key={a.n} className="attempt" data-outcome={a.end <= now ? a.outcome : "waiting"}
              style={{ left: left(a.start), width: width(a.start, a.end) }}>
              <span>{a.end > now ? `lần ${a.n}` : a.outcome === "attempt.timed_out" ? "hết giờ" : "xong"}</span>
            </div>
          ))}
        </div>
      </div>
      <div className="lane">
        <h4>Fakepay ghi sổ</h4>
        <div className="track">
          {handled.map((h) => (
            <div key={h.ms} className="charge" data-charged={h.charged} style={{ left: left(h.ms) }}>
              {h.charged ? "trừ tiền" : "bỏ qua"}
            </div>
          ))}
        </div>
      </div>
      {run.case.lateResponse && (
        <div className="lane">
          <h4>Trả lời bị giữ</h4>
          <div className="track held">
            {handled.map((h) => (
              <div key={h.ms} style={{ left: left(h.ms), width: width(h.ms, span) }} />
            ))}
          </div>
        </div>
      )}
      <div className="lane axis" aria-hidden="true">
        <h4 />
        <div className="track">
          {ticks.map((t) => (
            <span key={t} style={{ left: left(t) }}>{t} ms</span>
          ))}
        </div>
      </div>
    </div>
  );
}

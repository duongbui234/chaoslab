import type { View } from "./run";

// Vẽ các làn tới thời điểm now. tail là phần chừa bên phải để nhãn của mốc cuối không tràn ra ngoài.
export default function Timeline({ lanes, end, now, tail }: { lanes: View["lanes"]; end: number; now: number; tail: number }) {
  const span = Math.max(end * tail, 66); // ca không lỗi chỉ dài vài ms
  const percent = (ms: number) => `${(ms / span) * 100}%`;
  const step = [20, 100, 300, 500].find((s) => span / s < 5.5) ?? 1000; // nhiều mốc hơn thì chữ đè nhau
  const ticks = Array.from({ length: Math.floor(span / step) + 1 }, (_, i) => i * step).filter((t) => t < span * 0.95); // mốc sát mép sẽ tràn chữ ra ngoài

  return (
    <div className="timeline">
      {lanes.map((lane) => (
        <div className="lane" key={lane.name}>
          <h4>{lane.name}</h4>
          <div className="track">
            {lane.bars?.filter((b) => b.from <= now).map((b, i) => (
              <div key={i} className="bar" data-look={b.look}
                style={{ left: percent(b.from), width: percent(Math.min(b.to, now, span) - b.from) }}>
                {b.label && <span>{b.label}</span>}
              </div>
            ))}
            {lane.marks?.filter((m) => m.at <= now).map((m) => (
              <div key={m.at} className="mark" data-charged={m.charged} style={{ left: percent(m.at) }}>{m.label}</div>
            ))}
          </div>
        </div>
      ))}
      <div className="lane axis" aria-hidden="true">
        <h4 />
        <div className="track">
          {ticks.map((t) => <span key={t} style={{ left: percent(t) }}>{t} ms</span>)}
        </div>
      </div>
    </div>
  );
}

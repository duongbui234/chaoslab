import { useState } from "react";
import { money, type Run } from "./run";
import type { LabState } from "./use-lab";

// Một lượt thử: đoán, chạy, xem kết quả. Kết quả chỉ hiện khi đã phát lại xong để không lộ đáp án.
export function Trial({ lab, id, action, skippable }: { lab: LabState; id: string; action: string; skippable?: boolean }) {
  const ran = lab.runs[id] !== undefined;
  const guess: number | undefined = lab.guesses[id];
  const run = lab.seen(id);
  return (
    <>
      <fieldset className="guess" disabled={ran}>
        <legend>Bạn đoán khách bị trừ tiền mấy lần?</legend>
        {[0, 1, 2, 3].map((n) => (
          <label key={n}>
            <input type="radio" name={`guess-${id}`} checked={guess === n} onChange={() => lab.guess(id, n)} />
            <span>{n}</span>
          </label>
        ))}
      </fieldset>
      <div className="actions">
        <button className="primary" disabled={(guess === undefined && !ran) || lab.locked} onClick={() => lab.start(id)}>
          {lab.busy === id ? "Đang chạy…" : ran ? "Chạy lại" : action}
        </button>
        {skippable && guess === undefined && !ran && (
          <button className="plain" disabled={lab.locked} onClick={() => lab.start(id)}>Chạy luôn, không đoán</button>
        )}
      </div>
      <div aria-live="polite">
        {run && (
          <p className="outcome" data-ok={run.ok}>
            <strong>Khách bị trừ {run.charges} lần, tổng {money(run.charged)}.</strong>
            {guess !== undefined && (guess === run.charges ? " Bạn đoán đúng." : ` Bạn đoán ${guess} lần.`)}
          </p>
        )}
      </div>
    </>
  );
}

// Câu hỏi vì sao. Chọn đáp án nào cũng thấy lời giải thích; onAnswer mở bước tiếp theo.
export function Why({ options, children, onAnswer }: {
  options: { label: string; reply: string }[]; children: React.ReactNode; onAnswer: () => void;
}) {
  const [chosen, setChosen] = useState<number>();
  return (
    <>
      <fieldset className="causes">
        <legend>Chọn lời giải thích bạn thấy đúng</legend>
        {options.map((o, i) => (
          <label key={o.label}>
            <input type="radio" name={options[0].label} checked={chosen === i} onChange={() => { setChosen(i); onAnswer(); }} />
            {o.label}
          </label>
        ))}
      </fieldset>
      <div aria-live="polite">
        {chosen !== undefined && <><p>{options[chosen].reply}</p>{children}</>}
      </div>
    </>
  );
}

export function Compare({ columns }: { columns: [name: string, run: Run | undefined][] }) {
  const shown = columns.filter((c): c is [string, Run] => c[1] !== undefined);
  const rows: [string, (r: Run) => string | number][] = [
    ["Số request", (r) => r.requests],
    ["Số lần trừ", (r) => r.charges],
    ["Tổng đã trừ", (r) => money(r.charged)],
    ["Đơn hàng", (r) => r.orderStatus.replace("_", "_\u200b")], // cho phép xuống dòng sau dấu _
    ["Sổ sách", (r) => (r.ok ? "đúng" : "sai")],
  ];
  return (
    <div className="scroll">
      <table>
        <thead>
          <tr><td />{shown.map(([name]) => <th key={name} scope="col">{name}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map(([row, value]) => (
            <tr key={row}>
              <th scope="row">{row}</th>
              {shown.map(([name, r]) => <td key={name} data-ok={row === "Sổ sách" ? r.ok : undefined}>{value(r)}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export const source = (path: string) => `https://github.com/duongbui234/chaoslab/blob/main/internal/${path}`;

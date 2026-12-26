import { useState } from "react";
import { money, recorded, type Run } from "./run";
import type { LabState } from "./use-lab";

// Prediction là câu hỏi đoán trước khi chạy. Câu trả lời đúng được tính từ kết quả thật.
export type Prediction = {
  question: string;
  options: string[];
  answer: (run: Run) => number; // vị trí của lựa chọn đúng trong options
  outcome: (run: Run) => string;
};

const howManyCharges: Prediction = {
  question: "Bạn đoán khách bị trừ tiền mấy lần?",
  options: ["0", "1", "2", "3"],
  answer: (run) => run.charges,
  outcome: (run) => `Khách bị trừ ${run.charges} lần, tổng ${money(run.charged)}.`,
};

// Một lượt thử: đoán, chạy, xem kết quả. Kết quả chỉ hiện khi đã phát lại xong để không lộ đáp án.
export function Trial({ lab, id, action, skippable, prediction }: {
  lab: LabState; id: string; action: string; skippable?: boolean; prediction?: Prediction;
}) {
  const { question, options, answer, outcome } = prediction ?? howManyCharges;
  const ran = lab.runs[id] !== undefined;
  const guess: number | undefined = lab.guesses[id];
  const run = lab.seen(id);
  return (
    <>
      <fieldset className={prediction ? "causes" : "guess"} disabled={ran}>
        <legend>{question}</legend>
        {options.map((option, n) => (
          <label key={option}>
            <input type="radio" name={`guess-${id}`} checked={guess === n} onChange={() => lab.guess(id, n)} />
            <span>{option}</span>
          </label>
        ))}
      </fieldset>
      <div className="actions">
        <button className="primary" disabled={(guess === undefined && !ran) || lab.locked} onClick={() => lab.start(id)}>
          {lab.busy === id ? "Đang chạy…" : !ran ? action : recorded ? "Xem lại" : "Chạy lại"}
        </button>
        {skippable && guess === undefined && !ran && (
          <button className="plain" disabled={lab.locked} onClick={() => lab.start(id)}>Chạy luôn, không đoán</button>
        )}
      </div>
      <div aria-live="polite">
        {run && (
          <p className="outcome" data-ok={run.ok}>
            <strong>{outcome(run)}</strong>
            {guess !== undefined && (
              guess === answer(run) ? " Bạn đoán đúng." : prediction ? " Bạn đoán chưa đúng." : ` Bạn đoán ${guess} lần.`
            )}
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

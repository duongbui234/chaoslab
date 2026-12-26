"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { money, msOf, startRun, story, type CaseId, type Run } from "./run";
import Timeline from "./timeline";
import Topology from "./topology";

const SLOWDOWN = 5;
const code = "https://github.com/duongbui234/chaoslab/blob/main/internal";
const caseNames: Record<CaseId, string> = {
  off: "Idempotency tắt",
  on: "Idempotency bật",
  control: "Không có lỗi",
};

type Guesses = Partial<Record<CaseId, number>>;

export default function Lab() {
  const [runs, setRuns] = useState<Partial<Record<CaseId, Run>>>({});
  const [guesses, setGuesses] = useState<Guesses>({});
  const [watched, setWatched] = useState<Partial<Record<CaseId, true>>>({}); // đã xem hết phần phát lại
  const [shown, setShown] = useState<CaseId>("off");
  const [now, setNow] = useState(Infinity); // vị trí phát lại, tính bằng ms của lần chạy thật
  const [playing, setPlaying] = useState(false);
  const [busy, setBusy] = useState<CaseId | null>(null);
  const [error, setError] = useState("");
  const [cause, setCause] = useState("");
  const bench = useRef<HTMLElement>(null);
  const steps = useRef<HTMLDivElement>(null);

  const run = runs[shown];
  const told = useMemo(() => run && story(run), [run]);

  useEffect(() => {
    if (!playing || !told) return;
    let frame = 0;
    let began: number | undefined;
    const tick = (t: number) => {
      began ??= t;
      const ms = (t - began) / SLOWDOWN;
      if (ms >= told.end) return finish(shown);
      setNow(ms);
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [playing, told, shown]);

  function finish(id: CaseId) {
    setPlaying(false);
    setNow(Infinity);
    setWatched((w) => ({ ...w, [id]: true }));
  }

  function replay(id: CaseId) {
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) return finish(id);
    setNow(0);
    setPlaying(true);
  }

  async function start(id: CaseId) {
    setBusy(id);
    setError("");
    try {
      const result = await startRun(id);
      setRuns((r) => ({ ...r, [id]: result }));
      setShown(id);
      replay(id);
      // Trên màn hình hẹp, phần sơ đồ nằm dưới các bước nên cần kéo tới đó.
      if (matchMedia("(max-width: 960px)").matches) {
        bench.current?.scrollIntoView({ block: "start" });
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(null);
    }
  }

  function show(id: CaseId) {
    setPlaying(false);
    setNow(Infinity);
    setShown(id);
  }

  const off = watched.off && runs.off;
  const on = watched.on && runs.on;
  const control = watched.control && runs.control;
  const locked = busy !== null || playing;

  return (
    <div className="lab">
      <div className="steps" ref={steps}>
        <section>
          <h2>Câu trả lời đến quá trễ</h2>
          <p>
            Khách đặt một đơn 250.000đ. Cổng thanh toán, tên là Fakepay, trừ tiền ngay. Nhưng câu trả lời bị giữ lại 5
            giây trên đường về.
          </p>
          <p>Order service chỉ chờ 300 ms. Hết giờ thì nó thử lại, tối đa 3 lần.</p>
          <Guess id="off" guesses={guesses} setGuesses={setGuesses} disabled={!!runs.off} />
          <div className="actions">
            <button className="primary" disabled={(guesses.off === undefined && !runs.off) || locked} onClick={() => start("off")}>
              {busy === "off" ? "Đang chạy…" : runs.off ? "Chạy lại" : "Gây lỗi và chạy"}
            </button>
            {guesses.off === undefined && !runs.off && (
              <button className="plain" disabled={locked} onClick={() => start("off")}>Chạy luôn, không đoán</button>
            )}
          </div>
          <Outcome run={off} guess={guesses.off} />
        </section>

        {off && (
          <section>
            <h2>Vì sao một đơn bị trừ nhiều lần?</h2>
            <fieldset className="causes">
              <legend>Chọn lời giải thích bạn thấy đúng</legend>
              {[
                ["click", "Khách sốt ruột nên bấm mua nhiều lần"],
                ["timeout", "Order coi hết giờ chờ là thất bại và làm lại từ đầu"],
                ["race", "Fakepay xử lý nhiều request cùng lúc nên nhầm"],
              ].map(([value, label]) => (
                <label key={value}>
                  <input type="radio" name="cause" checked={cause === value} onChange={() => setCause(value)} />
                  {label}
                </label>
              ))}
            </fieldset>
            {cause && (
              <div className="answer" aria-live="polite">
                <p>
                  {cause === "timeout" && "Đúng vậy. "}
                  {cause === "click" && "Không phải: khách chỉ gửi một đơn. "}
                  {cause === "race" && "Không phải: ba request đến cách nhau 300 ms, Fakepay xử lý từng cái một. "}
                  Khi hết giờ, order chỉ biết là chưa nhận được trả lời. Nó không biết tiền đã bị trừ hay chưa. Nó gửi
                  lại, và với Fakepay mỗi request là một lần trừ tiền mới.
                </p>
                <p>Bỏ hẳn việc thử lại cũng không ổn: khách có thể đã mất tiền mà đơn vẫn treo.</p>
                <p><a href={`${code}/order/payment.go`}>Xem đoạn code thử lại</a></p>
              </div>
            )}
          </section>
        )}

        {off && cause && (
          <section>
            <h2>Bật idempotency, giữ nguyên lỗi</h2>
            <p>
              Mọi lần thử của một đơn đều mang cùng một key. Lúc nãy Fakepay bỏ qua key đó. Bây giờ nó sẽ kiểm tra: key
              đã có trong sổ thì trả lại kết quả cũ, không trừ thêm.
            </p>
            <p>Câu trả lời vẫn bị giữ 5 giây như trước.</p>
            <Guess id="on" guesses={guesses} setGuesses={setGuesses} disabled={!!runs.on} />
            <div className="actions">
              <button className="primary" disabled={guesses.on === undefined || locked} onClick={() => start("on")}>
                {busy === "on" ? "Đang chạy…" : runs.on ? "Chạy lại" : "Bật idempotency và chạy"}
              </button>
            </div>
            <Outcome run={on} guess={guesses.on} />
          </section>
        )}

        {off && on && (
          <section>
            <h2>Trước và sau khi bật idempotency</h2>
            <Compare runs={control ? [off, on, control] : [off, on]} />
            <p>
              Idempotency chặn được việc trừ tiền nhiều lần, nhưng không làm câu trả lời đến sớm hơn. Order vẫn không
              biết kết quả, nên đơn dừng ở <code>payment_unknown</code>. Hệ thống thật cần thêm bước đối soát: hỏi lại
              cổng thanh toán xem đơn này đã trừ tiền chưa.
            </p>
            {!control && (
              <button disabled={locked} onClick={() => start("control")}>
                {busy === "control" ? "Đang chạy…" : "Chạy thêm ca không có lỗi để đối chứng"}
              </button>
            )}
            <details>
              <summary>Nếu mỗi lần thử tạo một key mới thì khách bị trừ mấy lần?</summary>
              <p>
                Vẫn 3 lần. Key đại diện cho ý định “trả tiền cho đơn này”. Mỗi lần thử một key thì với Fakepay đó là ba
                ý định khác nhau. Vì vậy key phải được tạo một lần, trước lần thử đầu tiên.{" "}
                <a href={`${code}/fakepay/postgres.go`}>Xem cách Fakepay chặn key trùng</a>
              </p>
            </details>
          </section>
        )}
        {error && <p className="error" role="alert">{error}</p>}
      </div>

      <section className="bench" ref={bench} aria-label="Diễn biến của lần chạy">
        <div className="bench-head">
          <div role="group" aria-label="Chọn lần chạy để xem">
            {(["off", "on", "control"] as const).filter((id) => runs[id]).map((id) => (
              <button key={id} aria-pressed={shown === id} disabled={locked} onClick={() => show(id)}>{caseNames[id]}</button>
            ))}
          </div>
          {run && told && (
            <p>
              {playing ? `Đang phát chậm ${SLOWDOWN} lần. ` : ""}Lần chạy thật dài {told.end} ms.{" "}
              <button className="plain" onClick={() => (playing ? finish(shown) : replay(shown))}>{playing ? "Tới cuối" : "Phát lại"}</button>
            </p>
          )}
        </div>
        <Topology run={run} story={told} now={now} />
        <div className="evidence">
          <div>
            {run && told ? (
              <>
                <Timeline run={run} story={told} now={now} />
                <Ledger run={run} now={now} />
                <details>
                  <summary>Mọi sự kiện đã ghi</summary>
                  <ol className="events">
                    {run.events.map((e) => (
                      <li key={e.seq}>
                        <span>{msOf(run, e.at)} ms</span> {e.service} <code>{e.kind}</code>
                        {e.attempt ? ` lần ${e.attempt}` : ""}
                      </li>
                    ))}
                  </ol>
                </details>
              </>
            ) : (
              <p className="empty">Đoán một con số rồi chạy lab. Từng bước sẽ hiện ở đây.</p>
            )}
          </div>
          <Phone run={run} now={now} />
        </div>
        {run && !playing && (
          <button className="narrow-only" onClick={() => steps.current?.lastElementChild?.scrollIntoView()}>
            Làm tiếp bước sau
          </button>
        )}
      </section>
    </div>
  );
}

function Guess({ id, guesses, setGuesses, disabled }: {
  id: CaseId; guesses: Guesses; setGuesses: (update: (g: Guesses) => Guesses) => void; disabled: boolean;
}) {
  return (
    <fieldset className="guess" disabled={disabled}>
      <legend>Bạn đoán khách bị trừ tiền mấy lần?</legend>
      {[0, 1, 2, 3].map((n) => (
        <label key={n}>
          <input type="radio" name={`guess-${id}`} checked={guesses[id] === n}
            onChange={() => setGuesses((g) => ({ ...g, [id]: n }))} />
          <span>{n}</span>
        </label>
      ))}
    </fieldset>
  );
}

function Outcome({ run, guess }: { run?: Run; guess?: number }) {
  return (
    <div aria-live="polite">
      {run && (
        <p className="outcome" data-ok={run.ok}>
          <strong>Khách bị trừ {run.charges} lần, tổng {money(run.charged)}.</strong>
          {guess !== undefined && (guess === run.charges ? " Bạn đoán đúng." : ` Bạn đoán ${guess} lần.`)}
        </p>
      )}
    </div>
  );
}

function Compare({ runs }: { runs: Run[] }) {
  const rows: [string, (r: Run) => string | number][] = [
    ["Request tới Fakepay", (r) => r.requests],
    ["Số lần trừ tiền", (r) => r.charges],
    ["Tổng đã trừ", (r) => money(r.charged)],
    ["Trạng thái đơn", (r) => r.orderStatus.replace("_", "_\u200b")], // cho phép xuống dòng sau dấu _
    ["Sổ sách", (r) => (r.ok ? "đúng" : "sai")],
  ];
  return (
    <div className="scroll">
      <table>
        <thead>
          <tr><td />{runs.map((r) => <th key={r.case.id} scope="col">{{ off: "Tắt", on: "Bật", control: "Không có lỗi" }[r.case.id]}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map(([name, value]) => (
            <tr key={name}>
              <th scope="row">{name}</th>
              {runs.map((r) => <td key={r.case.id} data-ok={name === "Sổ sách" ? r.ok : undefined}>{value(r)}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Ledger({ run, now }: { run: Run; now: number }) {
  return (
    <table className="ledger">
      <caption>Sổ của Fakepay</caption>
      <thead>
        <tr><th scope="col">Lúc</th><th scope="col">Số tiền</th><th scope="col">Idempotency key</th></tr>
      </thead>
      <tbody>
        {run.ledger.map((row, i) => (
          // Giữ chỗ cho dòng chưa tới lượt để khung không nhảy khi đang phát
          <tr key={i} data-hidden={msOf(run, row.at) > now}>
            <td>{msOf(run, row.at)} ms</td>
            <td>{money(row.amount)}</td>
            <td>{row.key ? <code>{row.key}</code> : "bị bỏ qua"}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function Phone({ run, now }: { run?: Run; now: number }) {
  const notices = run?.ledger.filter((row) => msOf(run, row.at) <= now) ?? [];
  const total = notices.reduce((sum, row) => sum + row.amount, 0);
  return (
    <aside className="phone" aria-label="Điện thoại của khách">
      <h3>Điện thoại của khách</h3>
      {notices.length === 0 && <p className="empty">Chưa có thông báo nào.</p>}
      <ul>
        {notices.map((row, i) => (
          <li key={i}><strong>−{money(row.amount)}</strong>Thanh toán đơn hàng o-1</li>
        ))}
      </ul>
      {run && total > run.amount && <p className="overcharged">Bị trừ thừa {money(total - run.amount)}</p>}
    </aside>
  );
}

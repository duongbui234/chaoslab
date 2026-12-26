import { lengthOf, money, msOf, recorded, type Run, type View } from "./run";
import Timeline from "./timeline";
import Topology from "./topology";
import type { LabState } from "./use-lab";

// Khung bên phải: diễn biến của lần chạy đang chọn.
export default function Bench({ lab, view, names, tail }: { lab: LabState; view: View; names: Record<string, string>; tail: number }) {
  const { run, now, playing, shown } = lab;
  return (
    <section className="bench" ref={lab.bench} aria-label="Diễn biến của lần chạy">
      <div className="bench-head">
        <div role="group" aria-label="Chọn lần chạy để xem">
          {Object.keys(names).filter((id) => lab.runs[id]).map((id) => (
            <button key={id} aria-pressed={shown === id} disabled={lab.locked} onClick={() => lab.show(id)}>{names[id]}</button>
          ))}
        </div>
        {run && (
          <p>
            {playing ? `Đang phát chậm ${lab.slowdown} lần. ` : ""}{recorded ? "Bản ghi" : "Lần chạy thật"} dài {lengthOf(run)} ms.{" "}
            <button className="plain" onClick={() => (playing ? lab.finish(shown) : lab.replay(shown))}>
              {playing ? "Tới cuối" : "Phát lại"}
            </button>
            {run.traceUrl && !playing && <>{" "}<a href={run.traceUrl} target="_blank" rel="noreferrer">Xem trace</a></>}
          </p>
        )}
      </div>
      <Topology nodes={view.nodes} links={view.links} />
      <div className="evidence">
        <div>
          {run ? (
            <>
              <Timeline lanes={view.lanes} end={lengthOf(run)} now={now} tail={tail} />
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
        <button className="narrow-only" onClick={() => document.querySelector(".steps")?.lastElementChild?.scrollIntoView()}>
          Làm tiếp bước sau
        </button>
      )}
    </section>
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
        {run.ledger.length === 0 && <tr><td colSpan={3}>Không có dòng nào</td></tr>}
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

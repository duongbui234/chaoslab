"use client";

import Link from "next/link";
import { useState } from "react";
import Bench from "../bench";
import { Compare, source, Trial, Why } from "../parts";
import { basePath, eventsUntil, fakepayView, recorded, type Bar, type Run, type Tone, type View } from "../run";
import { useLab } from "../use-lab";

function view(run: Run | undefined, now: number): View {
  const events = eventsUntil(run, now);
  const pay = fakepayView(events);
  const at = (kind: string) => events.find((e) => e.kind === kind)?.ms;
  const published = at("message.published");
  const crashed = at("process.crashed");
  const restarted = at("process.started");
  const paid = at("order.paid");
  const acked = at("message.acked");
  const skipped = at("message.skipped");
  const received = events.filter((e) => e.kind === "message.received");
  const delivery = received.length;
  const dead = crashed !== undefined && restarted === undefined;
  // Giữa lúc chết và lần giao lại, worker sống nhưng không có việc: NATS vẫn đang đợi ack của lần trước.
  const working = delivery > 0 && acked === undefined && !(crashed !== undefined && delivery === 1);

  const worker: [string, Tone] = dead ? ["đã chết", "bad"]
    : skipped !== undefined ? ["đã có trong inbox", "good"]
    : working ? [`đang xử lý, lần ${delivery}`, "wait"]
    : acked !== undefined ? ["đã xong", "good"]
    : restarted !== undefined ? ["vừa sống lại", ""] : ["chưa có việc", ""];
  const queue: [string, Tone] = published === undefined ? ["hàng đợi trống", ""]
    : acked !== undefined ? ["đã nhận ack", "good"] : ["đang chờ ack", "wait"];

  return {
    nodes: [
      {
        id: "order", name: "Order service",
        text: paid !== undefined ? "đơn: paid" : published !== undefined ? "đơn: pending" : "chưa có đơn",
        tone: paid !== undefined ? "good" : published !== undefined ? "wait" : "",
      },
      { id: "nats", name: "NATS", text: queue[0], tone: queue[1] },
      { id: "worker", name: "Worker", text: worker[0], tone: worker[1] },
      pay.node,
    ],
    links: [
      { active: false },
      { active: working, label: delivery ? `giao ${delivery} lần` : undefined },
      { active: working, label: pay.label },
    ],
    lanes: [
      {
        name: "Worker",
        bars: [
          ...received.map((r): Bar => ({
            from: r.ms, to: (r.attempt === 1 ? crashed : undefined) ?? acked ?? Infinity, look: "work",
            label: r.attempt === 1 && crashed !== undefined ? undefined : `lần ${r.attempt}`,
          })),
          ...(crashed !== undefined ? [{ from: crashed, to: restarted ?? Infinity, look: "dead" as const, label: "chết" }] : []),
        ],
      },
      {
        name: "NATS chờ ack",
        bars: received.map((r, i): Bar => ({
          from: r.ms, to: received[i + 1]?.ms ?? acked ?? Infinity, look: "waiting",
          label: crashed !== undefined && i === 0 ? (received[1] ? "hết 2 giây, giao lại" : "chưa thấy ack") : undefined,
        })),
      },
      pay.lane,
    ],
  };
}

export default function WorkerCrash() {
  const lab = useLab("worker-crash");
  const [answered, setAnswered] = useState(false);
  const none = lab.seen("none");
  const inbox = lab.seen("inbox");
  const key = lab.seen("key");
  const control = lab.seen("control");
  const late = lab.seen("late-inbox");

  return (
    <div className="lab">
      <div className="steps">
        <section>
          <h2>Chết đúng lúc xấu nhất</h2>
          <p>
            Worker nhận đơn từ hàng đợi NATS, gọi Fakepay trừ 250.000đ, rồi ghi vào database là đơn đã thanh toán. Lab này
            giết worker ở giữa hai việc đó: tiền đã trừ, database chưa ghi gì.
          </p>
          <p>
            Làm xong một đơn, worker phải gửi ack để báo cho NATS. Không thấy ack trong 2 giây, NATS giao lại đơn cho
            worker vừa được khởi động lại.
          </p>
          <Trial lab={lab} id="none" action="Giết worker và chạy" skippable />
        </section>

        {none && (
          <section>
            <h2>Thử cách quen thuộc: inbox</h2>
            <p>
              Inbox là bảng ghi lại những message đã xử lý. Trước khi làm, worker tra bảng: có rồi thì bỏ qua. Dòng inbox
              được ghi trong cùng một transaction với trạng thái đơn, nên hai thứ luôn khớp nhau.
            </p>
            <p>Worker vẫn bị giết ở đúng chỗ cũ.</p>
            <Trial lab={lab} id="inbox" action="Bật inbox và chạy" />
          </section>
        )}

        {inbox && (
          <section>
            <h2>Vì sao inbox không chặn được?</h2>
            <Why onAnswer={() => setAnswered(true)} options={[
              { label: "NATS giao lại quá nhanh, inbox chưa kịp ghi", reply: "Không phải: NATS đợi đủ 2 giây, còn ghi inbox chỉ mất vài ms." },
              { label: "Message giao lại mang ID khác nên tra không ra", reply: "Không phải: giao lại bao nhiêu lần thì ID vẫn giữ nguyên." },
              { label: "Worker chết trước khi commit nên inbox vẫn trống", reply: "Đúng vậy." },
            ]}>
              <p>
                Dòng inbox chỉ được lưu khi transaction commit, mà worker chết trước đó. Lần giao lại tra bảng, không thấy
                gì, và trừ tiền tiếp.
              </p>
              <p>
                Đảo lại, ghi inbox trước rồi mới trừ tiền, cũng không ổn: chết ở giữa thì đơn bị coi là đã xử lý mà tiền
                chưa hề trừ. Transaction của bạn không ôm được việc xảy ra ở một công ty khác.
              </p>
              <p><a href={source("order/worker.go")}>Xem code của worker</a></p>
            </Why>
          </section>
        )}

        {inbox && answered && (
          <section>
            <h2>Thêm idempotency key</h2>
            <p>
              Worker gửi kèm một key cố định cho đơn này, và lần này Fakepay tôn trọng key đó. Worker vẫn chết, NATS vẫn
              giao lại.
            </p>
            <Trial lab={lab} id="key" action="Bật key và chạy" />
          </section>
        )}

        {none && inbox && key && (
          <section>
            <h2>Ba cách, cùng một cú chết</h2>
            <Compare columns={[["Không bảo vệ", none], ["Chỉ inbox", inbox], ["Inbox và key", key], ["Không chết", control]]} />
            <p>
              Fakepay vẫn bị gọi hai lần, nhưng lần sau nó thấy key đã có nên trả lại kết quả cũ. Nhờ vậy worker ghi nốt
              được đơn thành <code>paid</code>. Ở lab 1, đơn dừng ở <code>payment_unknown</code> vì không ai làm tiếp; ở
              đây hàng đợi lo việc làm tiếp, còn key làm cho việc đó an toàn.
            </p>
            {!control && (
              <button disabled={lab.locked} onClick={() => lab.start("control")}>
                {lab.busy === "control" ? "Đang chạy…" : "Chạy thêm ca worker không chết để đối chứng"}
              </button>
            )}
          </section>
        )}

        {key && (
          <section>
            <h2>Vậy inbox có thừa không?</h2>
            <p>
              Giết worker muộn hơn một chút: đã commit xong, chỉ chưa kịp gửi ack. Lần này chỉ bật inbox, không có key.
            </p>
            <Trial lab={lab} id="late-inbox" action="Giết worker sau khi commit" />
            {late && (
              <p>
                Inbox chặn ngay từ đầu, Fakepay chỉ bị gọi {late.requests} lần. Mỗi thứ lo một phần: inbox bảo vệ những gì
                nằm trong database của bạn, như trừ kho hay cộng điểm; key bảo vệ những gì nằm ở bên ngoài.
              </p>
            )}
            {(none?.traceUrl || recorded) && (
              <details>
                <summary>Trace trong Jaeger có thấy worker chết không?</summary>
                <p>
                  Không. Một span chỉ được gửi đi khi đã kết thúc, mà worker chết giữa chừng. Nhìn vào{" "}
                  {none?.traceUrl
                    ? <a href={none.traceUrl} target="_blank" rel="noreferrer">trace của ca không bảo vệ</a>
                    : "trace của ca không bảo vệ"}
                  : lần trừ tiền đầu tiên vẫn ở đó, nhưng mồ côi, không biết ai đã gọi. Vì vậy lab có nhật ký riêng, ghi xong
                  mới làm việc, và timeline bên cạnh được vẽ từ nhật ký đó.
                </p>
                {recorded && <p>Dòng cuối trong ảnh là lần trừ tiền đầu tiên, đứng riêng, không nối với worker nào.</p>}
                {recorded && (
                  <a href={`${basePath}/worker-crash-trace.png`}>
                    <img src={`${basePath}/worker-crash-trace.png`} width={1520} height={664}
                      alt="Trace trong Jaeger, được đánh dấu Incomplete. Span POST /charges đầu tiên của fakepay đứng riêng, không có span worker nào gọi nó." />
                  </a>
                )}
              </details>
            )}
            <p className="next">Lab tiếp theo: <Link href="/lost-message/">đơn hàng bị bỏ quên</Link></p>
          </section>
        )}
        {lab.error && <p className="error" role="alert">{lab.error}</p>}
      </div>
      <Bench lab={lab} view={view(lab.run, lab.now)} tail={1.28}
        names={{ none: "Không bảo vệ", inbox: "Chỉ inbox", key: "Inbox và key", control: "Không chết", "late-inbox": "Chết sau commit" }} />
    </div>
  );
}

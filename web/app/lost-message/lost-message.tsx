"use client";

import { useState } from "react";
import Bench from "../bench";
import { Compare, source, Trial, Why, type Prediction } from "../parts";
import { eventsUntil, fakepayView, money, type Bar, type Run, type Tone, type View } from "../run";
import { useLab } from "../use-lab";

function view(run: Run | undefined, now: number): View {
  const events = eventsUntil(run, now);
  const pay = fakepayView(events);
  const at = (kind: string, service?: string) => events.find((e) => e.kind === kind && (!service || e.service === service))?.ms;
  const count = (kind: string) => events.filter((e) => e.kind === kind).length;

  const created = at("order.created");
  const paid = at("order.paid");
  const published = count("message.published");
  const received = count("message.received");
  const acked = count("message.acked");
  const skipped = count("message.skipped");

  // Bar gạch chéo từ lúc service chết tới lúc nó sống lại.
  const dead = (service: string, label: string): Bar[] => {
    const crashed = at("process.crashed", service);
    return crashed === undefined ? [] : [{ from: crashed, to: at("process.started", service) ?? Infinity, look: "dead", label }];
  };
  const life = (service: string, otherwise: [string, Tone]): [string, Tone] =>
    at("process.crashed", service) === undefined ? otherwise
      : at("process.started", service) === undefined ? ["đã chết", "bad"] : otherwise;

  const order = life("order", at("process.started", "order") !== undefined ? ["vừa sống lại", ""] : created !== undefined ? ["đã lưu đơn", "good"] : ["chưa có đơn", ""]);
  const relay = life("relay",
    count("outbox.sent") ? ["đã gửi hết", "good"]
      : published ? ["đã gửi, chưa đánh dấu", "wait"]
      : count("outbox.saved") ? ["1 message chờ gửi", "wait"] : ["outbox trống", ""]);
  const queue: [string, Tone] = !published && !received ? ["hàng đợi trống", ""] : acked < Math.max(published, received) ? ["đang chờ ack", "wait"] : ["đã nhận ack", "good"];
  const worker: [string, Tone] = !received ? ["chưa có việc", ""]
    : acked < received ? ["đang xử lý", "wait"]
    : skipped ? ["bản trùng: bỏ qua", "good"] : ["đã xong", "good"];

  return {
    nodes: [
      { id: "order", name: "Order service", text: order[0], tone: order[1] },
      ...(run?.case.outbox ? [{ id: "relay", name: "Relay", text: relay[0], tone: relay[1] }] : []),
      { id: "nats", name: "NATS", text: queue[0], tone: queue[1] },
      { id: "worker", name: "Worker", text: worker[0], tone: worker[1] },
    ],
    links: [
      ...(run?.case.outbox ? [{ active: false }] : []),
      { active: false, label: published ? `gửi ${published} lần` : undefined },
      { active: received > acked, label: received ? `giao ${received} lần` : undefined },
    ],
    lanes: [
      {
        name: "Đơn hàng",
        bars: created === undefined ? [] : [{ from: created, to: paid ?? Infinity, look: "waiting", label: paid === undefined ? "pending" : undefined }],
        marks: paid === undefined ? [] : [{ at: paid, label: "paid", charged: false }],
      },
      // Xét cả lần chạy chứ không chỉ tới thời điểm now, để làn không đột ngột hiện ra giữa chừng.
      ...(run?.events.some((e) => e.kind === "process.crashed" && e.service === "order") ? [{ name: "Order", bars: dead("order", "chết") }] : []),
      ...(run?.case.outbox ? [{
        name: "Relay", bars: dead("relay", "gửi rồi chết"),
        marks: events.filter((e) => e.kind === "message.published" && !(e.attempt === 1 && at("process.crashed", "relay") !== undefined))
          .map((e) => ({ at: e.ms, label: e.attempt === 1 ? "gửi" : "gửi lại", charged: false })),
      }] : []),
      pay.lane,
    ],
  };
}

const fate: Prediction = {
  question: "Bạn đoán đơn này sẽ ra sao?",
  options: ["Vẫn được thanh toán, đúng một lần", "Kẹt mãi ở pending", "Khách bị trừ tiền hai lần"],
  answer: (run) => (run.orderStatus === "pending" ? 1 : run.charges > 1 ? 2 : 0),
  outcome: (run) =>
    run.orderStatus === "pending" ? "Đơn kẹt ở pending, không ai xử lý."
      : run.charges > 1 ? `Khách bị trừ ${run.charges} lần, tổng ${money(run.charged)}.` : "Đơn được thanh toán đúng một lần.",
};

export default function LostMessage() {
  const lab = useLab("lost-message");
  const [answered, setAnswered] = useState(false);
  const off = lab.seen("off");
  const on = lab.seen("on");
  const relay = lab.seen("relay");
  const relayInbox = lab.seen("relay-inbox");

  return (
    <div className="lab">
      <div className="steps">
        <section>
          <h2>Đơn đã lưu, message chưa gửi</h2>
          <p>
            Order nhận đơn 250.000đ, commit vào database, rồi mới gửi message. Lab giết tiến trình order ở giữa hai việc
            đó. Khách thấy lỗi mất kết nối, còn order sống lại sau chưa tới nửa giây.
          </p>
          <Trial lab={lab} id="off" action="Giết order và chạy" skippable prediction={fate} />
        </section>

        {off && (
          <section>
            <h2>Vì sao đơn kẹt mãi?</h2>
            <Why onAnswer={() => setAnswered(true)} options={[
              { label: "NATS làm mất message", reply: "Không phải: message chưa bao giờ tới NATS. Hàng đợi trống từ đầu tới cuối." },
              { label: "Worker bận nên chưa kịp xử lý", reply: "Không phải: worker rảnh từ đầu tới cuối, vì không có gì trong hàng đợi." },
              { label: "Không còn ai biết là phải gửi message", reply: "Đúng vậy." },
            ]}>
              <p>
                Việc “phải gửi message” chỉ nằm trong bộ nhớ của order, và mất theo tiến trình. Database chỉ còn một đơn
                pending, trông y như mọi đơn vừa tạo.
              </p>
              <p>
                Đảo lại, gửi trước rồi mới lưu, cũng không ổn: chết ở giữa thì worker trừ tiền cho một đơn không tồn tại.
              </p>
              <p><a href={source("order/order.go")}>Xem code của order</a></p>
            </Why>
          </section>
        )}

        {off && answered && (
          <section>
            <h2>Ghi việc cần gửi vào cùng transaction</h2>
            <p>
              Outbox là một bảng nằm chung database với đơn hàng. Order ghi đơn và message cần gửi trong một transaction:
              hoặc có cả hai, hoặc không có gì. Một tiến trình khác, gọi là relay, đọc bảng đó và gửi vào hàng đợi.
            </p>
            <p>Order vẫn bị giết ở đúng chỗ cũ.</p>
            <Trial lab={lab} id="on" action="Bật outbox và chạy" prediction={fate} />
          </section>
        )}

        {on && (
          <section>
            <h2>Relay cũng có thể chết</h2>
            <p>
              Lần này order sống, còn relay bị giết: message đã gửi đi, nhưng relay chưa kịp đánh dấu là đã gửi. Worker
              không dùng inbox.
            </p>
            <Trial lab={lab} id="relay" action="Giết relay và chạy" prediction={fate} />
            {relay && (
              <>
                <p>
                  Sống lại, relay thấy message vẫn chưa được đánh dấu nên gửi thêm lần nữa. Nó không có cách nào biết lần
                  trước đã tới nơi hay chưa.
                </p>
                <p>
                  Đánh dấu trước rồi mới gửi thì hết trùng, nhưng chết ở giữa sẽ mất hẳn message.{" "}
                  <a href={source("order/relay.go")}>Xem code của relay</a>
                </p>
              </>
            )}
          </section>
        )}

        {relay && (
          <section>
            <h2>Ghép với inbox của lab 2</h2>
            <p>
              Message gửi lại mang cùng một ID với bản trước. Worker bật inbox, và relay vẫn bị giết ở đúng chỗ cũ.
            </p>
            <Trial lab={lab} id="relay-inbox" action="Bật inbox và chạy" prediction={fate} />
          </section>
        )}

        {off && on && relay && relayInbox && (
          <section>
            <h2>Đổi “có lúc mất” lấy “có lúc trùng”</h2>
            <Compare columns={[["Không outbox", off], ["Có outbox", on], ["Relay chết", relay], ["Thêm inbox", relayInbox]]} />
            <p>
              Outbox không làm cho message đến đúng một lần. Nó đảm bảo message đến ít nhất một lần. Đó là một cuộc đổi
              chác có lợi: trùng thì phía nhận tự chặn được, còn mất thì không ai biết mà sửa.
            </p>
            {!lab.seen("control") && (
              <button disabled={lab.locked} onClick={() => lab.start("control")}>
                {lab.busy === "control" ? "Đang chạy…" : "Chạy ca không ai chết để đối chứng"}
              </button>
            )}
          </section>
        )}
        {lab.error && <p className="error" role="alert">{lab.error}</p>}
      </div>
      <Bench lab={lab} view={view(lab.run, lab.now)} tail={1.28}
        names={{ off: "Không outbox", on: "Có outbox", relay: "Relay chết", "relay-inbox": "Thêm inbox", control: "Không ai chết" }} />
    </div>
  );
}

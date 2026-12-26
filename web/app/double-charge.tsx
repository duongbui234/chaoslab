"use client";

import Link from "next/link";
import { useState } from "react";
import Bench from "./bench";
import { Compare, source, Trial, Why } from "./parts";
import { eventsUntil, fakepayView, type Bar, type Run, type View } from "./run";
import { useLab } from "./use-lab";

function view(run: Run | undefined, now: number): View {
  const events = eventsUntil(run, now);
  const pay = fakepayView(events);
  const attempts = events.filter((e) => e.kind === "attempt.started").map((started): Bar & { n: number } => {
    const ended = events.find((e) => e.attempt === started.attempt && e.seq > started.seq);
    const timedOut = ended?.kind === "attempt.timed_out";
    return {
      n: started.attempt!, from: started.ms, to: ended?.ms ?? Infinity, look: timedOut ? "timeout" : "work",
      label: !ended ? `lần ${started.attempt}` : timedOut ? "hết giờ" : "xong",
    };
  });
  const waiting = attempts.at(-1)?.to === Infinity;
  const timeouts = attempts.filter((a) => a.look === "timeout").length;
  const done = events.some((e) => e.kind === "order.paid" || e.kind === "order.payment_unknown");
  const late = !run || run.case.lateResponse;

  return {
    nodes: [
      {
        id: "order", name: "Order service",
        text: done ? `đơn: ${run!.orderStatus}` : waiting ? `đang chờ, lần ${attempts.length}` : "chưa có đơn",
        tone: done && run!.orderStatus === "paid" ? "good" : done || waiting ? "wait" : "",
      },
      { id: "toxiproxy", name: "Toxiproxy", text: late ? "giữ câu trả lời 5 giây" : "cho qua bình thường", tone: run && late ? "wait" : "" },
      pay.node,
    ],
    links: [
      { active: waiting, label: timeouts ? `hết giờ ${timeouts} lần` : undefined },
      { active: waiting, label: pay.label },
    ],
    lanes: [
      { name: "Order chờ", bars: attempts },
      pay.lane,
      ...(late ? [{ name: "Trả lời bị giữ", bars: pay.lane.marks.map((m): Bar => ({ from: m.at, to: Infinity, look: "held" })) }] : []),
    ],
  };
}

export default function DoubleCharge() {
  const lab = useLab("double-charge", 5);
  const [answered, setAnswered] = useState(false);
  const off = lab.seen("off");
  const on = lab.seen("on");
  const control = lab.seen("control");

  return (
    <div className="lab">
      <div className="steps">
        <section>
          <h2>Câu trả lời đến quá trễ</h2>
          <p>
            Khách đặt một đơn 250.000đ. Cổng thanh toán, tên là Fakepay, trừ tiền ngay. Nhưng câu trả lời bị giữ lại 5
            giây trên đường về.
          </p>
          <p>Order service chỉ chờ 300 ms. Hết giờ thì nó thử lại, tối đa 3 lần.</p>
          <Trial lab={lab} id="off" action="Gây lỗi và chạy" skippable />
        </section>

        {off && (
          <section>
            <h2>Vì sao một đơn bị trừ nhiều lần?</h2>
            <Why onAnswer={() => setAnswered(true)} options={[
              { label: "Khách sốt ruột nên bấm mua nhiều lần", reply: "Không phải: khách chỉ gửi một đơn." },
              { label: "Order coi hết giờ chờ là thất bại và làm lại từ đầu", reply: "Đúng vậy." },
              { label: "Fakepay xử lý nhiều request cùng lúc nên nhầm", reply: "Không phải: ba request đến cách nhau 300 ms, Fakepay xử lý từng cái một." },
            ]}>
              <p>
                Khi hết giờ, order chỉ biết là chưa nhận được trả lời. Nó không biết tiền đã bị trừ hay chưa. Nó gửi
                lại, và với Fakepay mỗi request là một lần trừ tiền mới.
              </p>
              <p>Bỏ hẳn việc thử lại cũng không ổn: khách có thể đã mất tiền mà đơn vẫn treo.</p>
              <p><a href={source("order/payment.go")}>Xem đoạn code thử lại</a></p>
            </Why>
          </section>
        )}

        {off && answered && (
          <section>
            <h2>Bật idempotency, giữ nguyên lỗi</h2>
            <p>
              Mọi lần thử của một đơn đều mang cùng một key. Lúc nãy Fakepay bỏ qua key đó. Bây giờ nó sẽ kiểm tra: key
              đã có trong sổ thì trả lại kết quả cũ, không trừ thêm.
            </p>
            <p>Câu trả lời vẫn bị giữ 5 giây như trước.</p>
            <Trial lab={lab} id="on" action="Bật idempotency và chạy" />
          </section>
        )}

        {off && on && (
          <section>
            <h2>Trước và sau khi bật idempotency</h2>
            <Compare columns={[["Tắt", off], ["Bật", on], ["Không có lỗi", control]]} />
            <p>
              Idempotency chặn được việc trừ tiền nhiều lần, nhưng không làm câu trả lời đến sớm hơn. Order vẫn không
              biết kết quả, nên đơn dừng ở <code>payment_unknown</code>. Hệ thống thật cần thêm bước đối soát: hỏi lại
              cổng thanh toán xem đơn này đã trừ tiền chưa.
            </p>
            {!control && (
              <button disabled={lab.locked} onClick={() => lab.start("control")}>
                {lab.busy === "control" ? "Đang chạy…" : "Chạy thêm ca không có lỗi để đối chứng"}
              </button>
            )}
            <details>
              <summary>Nếu mỗi lần thử tạo một key mới thì khách bị trừ mấy lần?</summary>
              <p>
                Vẫn 3 lần. Key đại diện cho ý định “trả tiền cho đơn này”. Mỗi lần thử một key thì với Fakepay đó là ba
                ý định khác nhau. Vì vậy key phải được tạo một lần, trước lần thử đầu tiên.{" "}
                <a href={source("fakepay/postgres.go")}>Xem cách Fakepay chặn key trùng</a>
              </p>
            </details>
            <p className="next">Lab tiếp theo: <Link href="/worker/">worker bị giết giữa chừng</Link></p>
          </section>
        )}
        {lab.error && <p className="error" role="alert">{lab.error}</p>}
      </div>
      <Bench lab={lab} view={view(lab.run, lab.now)} tail={1.06}
        names={{ off: "Idempotency tắt", on: "Idempotency bật", control: "Không có lỗi" }} />
    </div>
  );
}

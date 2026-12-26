import type { Metadata } from "next";
import WorkerCrash from "./worker-crash";

export const metadata: Metadata = { title: "Worker chết giữa chừng" };

export default function Page() {
  return (
    <main>
      <header className="intro">
        <h1><span>Worker chết sau khi trừ tiền.</span> <span>Ai dọn phần còn lại?</span></h1>
        <p>
          Lần này order không gọi cổng thanh toán. Nó gửi đơn vào hàng đợi, một worker lấy ra xử lý, và lab giết tiến
          trình worker đó thật.
        </p>
      </header>
      <WorkerCrash />
    </main>
  );
}

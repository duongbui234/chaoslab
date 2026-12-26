import type { Metadata } from "next";
import LostMessage from "./lost-message";

export const metadata: Metadata = { title: "Đơn hàng bị bỏ quên" };

export default function Page() {
  return (
    <main>
      <header className="intro">
        <h1><span>Order lưu đơn xong thì chết.</span> <span>Ai còn nhớ tới đơn đó?</span></h1>
        <p>
          Order lưu đơn vào database, rồi gửi message cho worker. Đó là hai nơi khác nhau, nên luôn có một khoảng hở ở
          giữa. Lab giết order đúng ở khoảng hở đó.
        </p>
      </header>
      <LostMessage />
    </main>
  );
}

import DoubleCharge from "./double-charge";

export default function Page() {
  return (
    <main>
      <header className="intro">
        <h1><span>Khách bấm mua một lần.</span> <span>Khách bị trừ tiền mấy lần?</span></h1>
        <p>
          Lab này chạy một hệ thống đặt hàng thật trong Docker, gây ra đúng một lỗi, rồi mở sổ của cổng thanh toán ra
          đếm.
        </p>
      </header>
      <DoubleCharge />
    </main>
  );
}

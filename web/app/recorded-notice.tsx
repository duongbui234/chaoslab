"use client";

import { useEffect, useState } from "react";
import { loadRecording } from "./run";

// Nói rõ đây là bản ghi, để không ai tưởng nút bấm trên trang đang giết một tiến trình thật.
export default function RecordedNotice() {
  const [when, setWhen] = useState("");
  useEffect(() => {
    loadRecording().then(
      (r) => setWhen(` lúc ${new Date(r.recordedAt).toLocaleString("vi-VN", { dateStyle: "short", timeStyle: "short" })}`),
      () => {}, // lỗi tải bản ghi sẽ hiện khi người dùng bấm chạy
    );
  }, []);
  return (
    <aside className="notice" aria-label="Về trang này">
      <p>
        Đây là bản phát lại: mỗi nút chạy sẽ chiếu một lần chạy thật đã ghi{when}. Muốn tự tay giết tiến trình thật,{" "}
        <a href="https://github.com/duongbui234/chaoslab#chạy-lab">chạy lab trên máy bạn</a>, chỉ cần Docker.
      </p>
    </aside>
  );
}

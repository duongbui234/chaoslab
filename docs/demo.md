# Kịch bản demo 3 phút

Dùng khi trình bày trực tiếp, ví dụ lúc phỏng vấn. Chuẩn bị trước: `docker compose up -d --build --wait`, rồi mở http://localhost:8080/worker/. Không có Docker thì dùng [bản phát lại](https://duongbui234.github.io/chaoslab/worker/), nhưng nói rõ đó là bản ghi.

Chỉ demo lab 2. Một lab kể trọn vẹn thuyết phục hơn ba lab lướt qua.

| Thời gian | Làm | Nói |
|---|---|---|
| 0:00 | Để nguyên trang | "Worker trừ tiền xong thì chết, chưa kịp lưu gì vào database. Theo anh/chị, khách bị trừ tiền mấy lần?" Đợi họ trả lời. |
| 0:20 | Chọn đúng con số họ đoán, bấm **Giết worker và chạy** | "Đây là tiến trình thật bị giết, không phải mô phỏng." |
| 0:35 | Chỉ vào timeline | "Worker sống lại sau 0,2 giây, nhưng NATS không biết. Nó đợi đủ 2 giây không thấy ack mới giao lại. Khách bị trừ hai lần." |
| 0:55 | Bật inbox và chạy | "Cách quen thuộc là inbox. Mình đoán thử xem có đủ không." |
| 1:15 | Chỉ vào kết quả vẫn sai | "Vẫn hai lần. Dòng inbox nằm trong transaction chưa commit nên mất theo worker, còn tiền thì đã đi. Transaction của mình không ôm được việc xảy ra ở công ty khác." |
| 1:40 | Bật key và chạy | "Nên key phải gửi tới chính cổng thanh toán. Nó vẫn bị gọi hai lần, nhưng chỉ trừ một lần, và nhờ lần gọi sau mà đơn được ghi nốt thành paid." |
| 2:05 | Mở **Xem trace** của ca đầu tiên | "Trace không thấy worker chết, vì span chỉ được gửi khi đã kết thúc. Nên hệ thống có nhật ký riêng." |
| 2:30 | Mở trang Actions của repo | "Mỗi lần sửa code, CI giết lại các tiến trình này. Ca không có bảo vệ mà tự nhiên ra đúng cũng bị coi là lỗi, vì lúc đó lab không còn dạy đúng nữa." |

## Câu hỏi hay gặp

**Sao không dùng Kafka?** Xem [ADR 3](adr/0003-nats-thay-vi-kafka.md). Nói thẳng: NATS làm câu chuyện ngắn và rõ hơn, và ba cách bảo vệ này vẫn cần khi đổi sang Kafka.

**Thế "exactly once" thì sao?** Hàng đợi chỉ hứa được trong phạm vi của nó. Việc trừ tiền nằm ngoài phạm vi đó, nên vẫn phải có key ở phía cổng thanh toán.

**Nếu cổng thanh toán không hỗ trợ key?** Hỏi lại họ xem đơn này đã trừ tiền chưa trước khi trừ tiếp. Cách này thu hẹp khoảng hở chứ không đóng được nó.

**Làm sao biết bộ kiểm tra đúng?** Nó đọc thẳng sổ, không dùng lại code của service, và ca không có bảo vệ bắt buộc phải báo sai.

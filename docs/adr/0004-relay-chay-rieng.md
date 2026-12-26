# 4. Relay của outbox chạy riêng và quét bảng

Ngày 26/12/2026. Trạng thái: đang dùng.

## Bối cảnh

Với outbox, order ghi đơn hàng và message cần gửi trong cùng một transaction. Cần một thứ đọc bảng đó và gửi vào NATS. Có hai câu hỏi: nó sống ở đâu, và làm sao biết message nào chưa gửi.

## Quyết định

Relay là một tiến trình riêng. Cứ 100 ms nó lấy dòng cũ nhất có `sent_at` còn trống, gửi đi, rồi đánh dấu.

- **Không chạy chung với order.** Nếu chung, relay có thể kịp gửi trong khoảnh khắc trước khi order chết, và cùng một ca sẽ lúc ra kết quả này, lúc ra kết quả khác.
- **Dùng cột trạng thái, không nhớ "ID cuối cùng đã đọc".** ID được cấp trước khi commit, nên dòng có ID nhỏ có thể xuất hiện sau dòng có ID lớn. Đọc theo ID cuối cùng sẽ [bỏ sót vĩnh viễn những dòng đó](https://event-driven.io/en/ordering_in_postgres_outbox/).
- **Gửi trước, đánh dấu sau.** Chết ở giữa thì gửi trùng. Làm ngược lại thì chết ở giữa sẽ mất message.
- **Phía nhận không dựa vào `Nats-Msg-Id`.** NATS chỉ chống trùng trong một khoảng, mặc định 2 phút. Relay chết lâu hơn thế thì bản trùng vẫn lọt. Worker dùng inbox.

## Hệ quả

- Message tới ít nhất một lần, nên phía nhận bắt buộc phải tự chống trùng.
- Message trễ thêm tối đa khoảng 100 ms.
- Chỉ được chạy một relay. Hai relay cùng đọc sẽ gửi trùng và làm đảo thứ tự.
- Bảng `outbox` lớn dần; chưa có bước dọn các dòng đã gửi.

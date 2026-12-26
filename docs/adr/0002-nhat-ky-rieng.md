# 2. Có nhật ký riêng, không dựa vào trace

Ngày 26/12/2026. Trạng thái: đang dùng.

## Bối cảnh

Timeline là thứ thuyết phục nhất của lab, và khoảnh khắc quan trọng nhất trên đó là lúc tiến trình chết. OpenTelemetry là lựa chọn tự nhiên, nhưng span [chỉ được gửi đi sau khi đã kết thúc](https://github.com/open-telemetry/opentelemetry-specification/blob/v1.64.0/specification/trace/sdk.md#simple-processor). Worker chết giữa chừng thì span của nó không bao giờ kết thúc.

Chạy thử với Jaeger đúng như vậy: trace bị đánh dấu "Incomplete", và lần gọi Fakepay đầu tiên đứng một mình, không có span nào cho biết ai đã gọi.

## Quyết định

Mỗi service ghi sự kiện vào bảng `run_events`. Việc ghi phải xong rồi mới làm tiếp, và không nằm trong transaction nghiệp vụ, vì rollback sẽ xóa luôn bằng chứng. Timeline, việc chờ hệ thống lắng xuống và bộ kiểm tra đều đọc từ bảng này.

Trace vẫn có, để xem chi tiết kỹ thuật, và chỉ bật khi chạy từ trang web.

## Hệ quả

- Lúc chết luôn hiện trên timeline, và lab có thể nói "đã xong" mà không phải chờ một khoảng thời gian đoán mò.
- Mỗi sự kiện tốn thêm một lượt ghi vào database. Mọi ca đều chịu như nhau nên so sánh vẫn công bằng, nhưng thời gian đo được không đại diện cho một hệ thống không có nhật ký.
- Nhật ký nằm chung PostgreSQL với dữ liệu nghiệp vụ. Nếu có lab làm hỏng chính PostgreSQL thì phải tách ra.

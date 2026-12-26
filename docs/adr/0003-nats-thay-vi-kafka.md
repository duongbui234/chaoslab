# 3. Dùng NATS JetStream thay vì Kafka

Ngày 26/12/2026. Trạng thái: đang dùng.

## Bối cảnh

Lab 2 và 3 cần một hàng đợi giao lại message khi worker chết. Người học phải thấy được chuyện đó trong vài giây và hiểu vì sao.

## Quyết định

Dùng NATS JetStream:

- Ack từng message. Không có ack trong 2 giây thì giao lại. Cả câu chuyện gói trong một con số, vẽ được thành một thanh trên timeline.
- Server nhúng thẳng được vào test Go, nên mỗi ca test có một hàng đợi riêng.

Với Kafka, consumer thường commit offset chứ không ack từng message, nên một worker chết sẽ kéo theo cả partition được chia lại. Đó là một bài học khác, dài hơn. Share group của Kafka ack từng bản ghi và [dùng được cho production từ bản 4.2](https://kafka.apache.org/blog/2026/02/17/apache-kafka-4.2.0-release-announcement/); nếu làm lab Kafka thì nên xem lại lựa chọn này.

## Hệ quả

- Kafka xuất hiện trong tin tuyển dụng nhiều hơn NATS trên 50 lần theo Sumble ([Kafka](https://sumble.com/tech/kafka), [NATS](https://sumble.com/tech/nats)). Dự án này không chứng minh được kinh nghiệm Kafka.
- JetStream không có dead letter queue sẵn. Message thất bại quá 5 lần sẽ nằm im trong stream.
- Lấy từng message một bằng `Next()`. `Consume()` mặc định lấy trước tới 500 message; đo thử với thời gian ack ngắn, 20 message đã bị xử lý 60 lần dù không có gì chết.
- Inbox, outbox và idempotency key vẫn cần thiết khi đổi sang Kafka. Nếu làm, hãy viết một lab riêng thay vì một interface chung cho cả hai, vì ack và commit offset không tương đương nhau.

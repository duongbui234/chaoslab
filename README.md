# ChaosLab

Một lab gây lỗi có chủ đích trên hệ thống đặt hàng, rồi kiểm tra sổ sách xem khách có bị trừ tiền sai không.

> Tên tạm, sẽ đổi trước khi công khai.

## Hiện có gì

Một bài test Go dựng lại lỗi trừ tiền nhiều lần. Cổng thanh toán giả đã trừ tiền nhưng trả lời quá trễ, nên phía gọi tưởng thất bại và thử lại.

| Ca | Số request | Số lần trừ tiền |
|---|---|---|
| Đối chứng: không có lỗi | 1 | 1 |
| Trả lời trễ, idempotency tắt | 3 | **3** |
| Trả lời trễ, idempotency bật | 3 | 1 |

Mọi thứ đang chạy trong bộ nhớ, chưa có service, database hay giao diện.

## Chạy thử

Cần Go 1.21 trở lên; lệnh `go` sẽ tự tải đúng bản ghi trong `go.mod`.

```sh
go test -race -v .
```

## Bước tiếp theo

- [ ] Chạy lại đúng ba ca này trên PostgreSQL, thêm ca 10 request song song cùng key
- [ ] Docker Compose và một lệnh chạy lab
- [ ] Trang web: đoán kết quả, chạy, xem timeline, bật pattern, so sánh

## Không làm trong 12 tuần đầu

- Scenario builder kéo thả
- Kafka
- Đăng nhập, tài khoản người dùng
- Kubernetes
- Triển khai lên cloud

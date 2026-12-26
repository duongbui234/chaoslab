# ChaosLab

Một lab gây lỗi có chủ đích trên hệ thống đặt hàng, rồi kiểm tra sổ sách xem khách có bị trừ tiền sai không.

> Tên tạm, sẽ đổi trước khi công khai.

## Hiện có gì

Một lab dựng lại lỗi trừ tiền nhiều lần. Cổng thanh toán giả (`fakepay`) đã trừ tiền nhưng trả lời quá trễ, nên order service tưởng thất bại và thử lại. Order service gọi `fakepay` qua HTTP thật, còn đơn hàng, sổ tiền và nhật ký nằm trong PostgreSQL.

| Ca | Số request | Số lần trừ tiền | Trạng thái đơn |
|---|---|---|---|
| Đối chứng: không có lỗi | 1 | 1 | `paid` |
| Trả lời trễ, idempotency tắt | 3 | **3** | `payment_unknown` |
| Trả lời trễ, idempotency bật | 3 | 1 | `payment_unknown` |
| 10 request song song, cùng key | 10 | 1 | |

Ở ca thứ ba, idempotency giữ cho khách chỉ bị trừ một lần, nhưng order service vẫn không biết thanh toán đã thành công. Vì vậy đơn dừng ở `payment_unknown` chứ không phải `failed`, và cần một bước đối soát để đi tiếp.

## Chạy thử

Cần Docker và Go 1.21 trở lên; lệnh `go` sẽ tự tải đúng bản ghi trong `go.mod`.

```sh
go test -race -v ./internal/scenario   # chạy lab, in bảng trước/sau và timeline
go test -race ./...                    # mọi test
go test -race -short ./...             # chỉ phần không cần Docker
```

## Cấu trúc

| Thư mục | Vai trò |
|---|---|
| `internal/order` | Nhận đơn, gọi cổng thanh toán, timeout và thử lại |
| `internal/fakepay` | Cổng thanh toán giả: sổ tiền, công tắc idempotency, lỗi trả lời trễ |
| `internal/runlog` | Nhật ký sự kiện của mỗi lần chạy |
| `internal/scenario` | Chạy lab từ đầu đến cuối và kiểm tra sổ sách |
| `internal/db` | Schema và migration |

## Giới hạn đã biết

- Order và fakepay còn chạy chung một tiến trình; tách container ở bước tiếp theo.
- Thử lại ngay lập tức, chưa có backoff và jitter.
- Fakepay chưa từ chối khi cùng một key được dùng lại với số tiền khác.
- Chưa có đối soát cho đơn `payment_unknown`.

## Bước tiếp theo

- [x] Chạy lại ba ca trên PostgreSQL, thêm ca 10 request song song cùng key
- [ ] Docker Compose và một lệnh chạy lab
- [ ] Trang web: đoán kết quả, chạy, xem timeline, bật pattern, so sánh

## Không làm trong 12 tuần đầu

- Scenario builder kéo thả
- Kafka
- Đăng nhập, tài khoản người dùng
- Kubernetes
- Triển khai lên cloud

# ChaosLab

Một lab gây lỗi có chủ đích trên hệ thống đặt hàng, rồi kiểm tra sổ sách xem khách có bị trừ tiền sai không.

> Tên tạm, sẽ đổi trước khi công khai.

## Chạy lab

Chỉ cần Docker:

```sh
docker compose run --rm --build lab
```

Khách đặt đúng một đơn 250.000đ. Cổng thanh toán trừ tiền ngay nhưng trả lời quá trễ, nên order service tưởng thất bại và thử lại. Lab chạy ba ca rồi đọc sổ sách:

```text
Ca                             Request   Lần trừ tiền   Đã trừ / phải trừ   Trạng thái đơn    Sổ sách
đối chứng: không có lỗi        1         1              250000 / 250000     paid              đúng
trả lời trễ, idempotency tắt   3         3              750000 / 250000     payment_unknown   SAI
trả lời trễ, idempotency bật   3         1              250000 / 250000     payment_unknown   đúng
```

Dưới bảng là timeline từng bước của ca sai. Lệnh trả về mã lỗi khác 0 nếu bất kỳ ca nào không ra đúng kết quả trên, kể cả khi ca "tắt" tự nhiên đúng: lúc đó chính lab đang hỏng.

Ở ca thứ ba, idempotency giữ cho khách chỉ bị trừ một lần, nhưng order service vẫn không biết thanh toán đã thành công. Vì vậy đơn dừng ở `payment_unknown` chứ không phải `failed`, và cần một bước đối soát để đi tiếp.

```sh
docker compose exec db psql -U lab -c 'TABLE ledger'   # tự xem sổ
docker compose down -v                                 # dọn sạch
```

## Các thành phần

```text
lab ──► order ──► toxiproxy ──► fakepay
 │        │      (tiêm lỗi)        │
 └────────┴────► PostgreSQL ◄──────┘
```

Tất cả là một binary Go với nhiều lệnh con, mỗi service một container.

| Thư mục | Vai trò |
|---|---|
| `cmd/chaoslab` | Các lệnh `order`, `fakepay`, `migrate`, `run double-charge` |
| `internal/order` | Nhận đơn, gọi cổng thanh toán, timeout và thử lại |
| `internal/fakepay` | Cổng thanh toán giả và sổ tiền; không chứa code tạo lỗi |
| `internal/scenario` | Tiêm lỗi, chạy lab, kiểm tra sổ sách; test và CLI dùng chung |
| `internal/run` | Công tắc pattern của mỗi lần chạy, truyền qua header |
| `internal/runlog` | Nhật ký sự kiện |
| `internal/db` | Schema và migration |

## Test

Cần Go 1.21 trở lên (tự tải đúng bản ghi trong `go.mod`) và Docker cho phần PostgreSQL.

```sh
go test -race ./...          # mọi test
go test -race -short ./...   # chỉ phần không cần Docker
```

Test chạy đúng lab ở trên với Toxiproxy nhúng trong tiến trình, thêm ca 10 request song song cùng key: khách chỉ được bị trừ một lần.

## Giới hạn đã biết

- Mọi service dùng chung một database. Cổng thanh toán thật có database riêng; sẽ tách khi có lab làm hỏng database.
- Thử lại ngay lập tức, chưa có backoff và jitter.
- Fakepay chưa từ chối khi cùng một key được dùng lại với số tiền khác.
- Chưa có đối soát cho đơn `payment_unknown`.

## Bước tiếp theo

- [x] Chạy lab trên PostgreSQL
- [x] Docker Compose và một lệnh chạy lab
- [ ] Trang web: đoán kết quả, chạy, xem timeline, bật pattern, so sánh

## Không làm trong 12 tuần đầu

- Scenario builder kéo thả
- Kafka
- Đăng nhập, tài khoản người dùng
- Kubernetes
- Triển khai lên cloud

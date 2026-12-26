# ChaosLab

Một lab gây lỗi có chủ đích trên hệ thống đặt hàng, rồi kiểm tra sổ sách xem khách có bị trừ tiền sai không.

> ChaosLab là tên tạm.

![Đoán một lần, chạy lab và thấy khách bị trừ tiền ba lần; bật idempotency thì chỉ còn một lần](docs/lab.gif)

## Chạy lab

Chỉ cần Docker:

```sh
docker compose up --build
```

Mở <http://localhost:8080>, đoán khách bị trừ tiền mấy lần, rồi gây lỗi và xem từng bước. Nếu cổng 8080 đang bận: `CHAOSLAB_PORT=8090 docker compose up --build`.

Muốn chạy trong terminal, không cần giao diện:

```sh
docker compose run --rm --build lab
```

Lệnh này chạy cả hai lab, in bảng và timeline từng bước. Thêm `run worker-crash` ở cuối để chỉ chạy một lab. Nó trả về mã lỗi khác 0 nếu bất kỳ ca nào không ra đúng kết quả bên dưới, kể cả khi ca không có bảo vệ tự nhiên đúng: lúc đó chính lab đang hỏng.

```sh
docker compose exec db psql -U lab -c 'TABLE ledger'   # tự xem sổ
docker compose down -v                                 # dọn sạch
```

### Lab 1: Câu trả lời đến quá trễ

Khách đặt đúng một đơn 250.000đ. Cổng thanh toán trừ tiền ngay nhưng trả lời quá trễ, nên order service tưởng thất bại và thử lại.

| Ca | Request | Lần trừ tiền | Trạng thái đơn |
|---|---|---|---|
| Không có lỗi | 1 | 1 | `paid` |
| Trả lời trễ, idempotency tắt | 3 | **3** | `payment_unknown` |
| Trả lời trễ, idempotency bật | 3 | 1 | `payment_unknown` |

Idempotency giữ cho khách chỉ bị trừ một lần, nhưng order service vẫn không biết thanh toán đã thành công. Vì vậy đơn dừng ở `payment_unknown` chứ không phải `failed`, và cần một bước đối soát để đi tiếp.

### Lab 2: Worker bị giết giữa chừng

Order gửi đơn vào hàng đợi NATS, một worker lấy ra xử lý. Worker trừ tiền xong thì bị giết thật (`os.Exit(137)`), NATS không thấy ack nên giao lại đơn cho worker vừa sống lại.

| Worker chết lúc nào | Bảo vệ | Request | Lần trừ tiền |
|---|---|---|---|
| Không chết | không | 1 | 1 |
| Đã trừ tiền, chưa commit | không | 2 | **2** |
| Đã trừ tiền, chưa commit | chỉ inbox | 2 | **2** |
| Đã trừ tiền, chưa commit | inbox và idempotency key | 2 | 1 |
| Đã commit, chưa ack | không | 2 | **2** |
| Đã commit, chưa ack | chỉ inbox | 1 | 1 |

Inbox (bảng ghi lại message đã xử lý) là cách chống trùng quen thuộc, nhưng ở dòng thứ ba nó không cứu được khách. Dòng inbox nằm trong transaction chưa kịp commit nên mất theo worker, còn tiền thì đã đi. Transaction trong database của bạn không ôm được việc xảy ra ở một công ty khác; muốn an toàn thì chính công ty đó phải nhận ra key trùng.

## Các thành phần

```text
Lab 1   order ──► toxiproxy ──► fakepay
                  (giữ câu trả lời)

Lab 2   order ──► NATS ──► worker ──► fakepay
                          (bị giết)
```

Hàng đợi là NATS JetStream vì nó ack từng message và thời gian chờ giao lại là một con số dễ thấy, nên lab ngắn và rõ. Kafka commit theo offset nên câu chuyện sẽ khác.

`web` và `lab` là hai cách chạy cùng một hàm trong `internal/scenario`. Mọi thành phần ghi vào chung một PostgreSQL.

Phần Go là một binary với nhiều lệnh con, mỗi service một container. Giao diện là file tĩnh do Next.js xuất ra, được server Go phục vụ cùng chỗ với API nên không cần chạy thêm Node.

Một lần chạy chỉ dài một, hai giây. Vì vậy trang web chạy lab xong rồi mới phát lại chậm các sự kiện đã ghi, thay vì cập nhật trực tiếp.

| Thư mục | Vai trò |
|---|---|
| `web` | Giao diện: Next.js, React Flow |
| `cmd/chaoslab` | Các lệnh `run`, `web`, `order`, `worker`, `fakepay`, `migrate` |
| `internal/web` | API chạy lab và phục vụ giao diện |
| `internal/order` | Nhận đơn, gọi cổng thanh toán, thử lại; hàng đợi, worker, inbox và các điểm chết |
| `internal/fakepay` | Cổng thanh toán giả và sổ tiền; không chứa code tạo lỗi |
| `internal/scenario` | Tiêm lỗi, chạy lab, kiểm tra sổ sách; test và CLI dùng chung |
| `internal/run` | Công tắc pattern và điểm chết của mỗi lần chạy, truyền qua header |
| `internal/runlog` | Nhật ký sự kiện |
| `internal/db` | Schema và migration |

## Test

Cần Go 1.21 trở lên (tự tải đúng bản ghi trong `go.mod`) và Docker cho phần PostgreSQL.

```sh
go test -race ./...          # mọi test
go test -race -short ./...   # chỉ phần không cần Docker
```

```sh
docker compose up -d --build --wait
cd web && npm ci && npm run e2e   # đi hết lab trên trình duyệt, cần Chrome
npm run dev                       # sửa giao diện, tự chuyển /api sang container
```

Test Go chạy đúng hai lab ở trên. Toxiproxy và NATS được nhúng trong tiến trình test, còn worker chạy ở một tiến trình riêng để giết được thật. Ngoài ra có ca 10 request song song cùng key: khách chỉ được bị trừ một lần.

## Giới hạn đã biết

- Lưu đơn rồi mới gửi vào hàng đợi là hai bước rời: chết ở giữa thì đơn kẹt ở `pending`. Lab outbox sẽ xử lý.
- Message thất bại quá 5 lần sẽ nằm im trong stream; chưa có dead letter queue.
- Mọi service dùng chung một database. Cổng thanh toán thật có database riêng; sẽ tách khi có lab làm hỏng database.
- Thử lại ngay lập tức, chưa có backoff và jitter.
- Fakepay chưa từ chối khi cùng một key được dùng lại với số tiền khác.
- Chưa có đối soát cho đơn `payment_unknown`.

## Bước tiếp theo

- [x] Chạy lab trên PostgreSQL
- [x] Docker Compose và một lệnh chạy lab
- [x] Trang web: đoán kết quả, chạy, xem timeline, bật pattern, so sánh
- [x] Lab worker bị giết giữa chừng
- [ ] Lab outbox: đơn kẹt mãi vì mất event

## Không làm trong 12 tuần đầu

- Scenario builder kéo thả
- Kafka
- Đăng nhập, tài khoản người dùng
- Kubernetes
- Triển khai lên cloud

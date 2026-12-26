# ChaosLab

Giết payment worker ngay sau khi nó gọi cổng thanh toán. Khách có bị trừ tiền hai lần không? ChaosLab chạy một hệ thống đặt hàng thật, gây ra đúng lỗi đó, rồi mở sổ sách ra kiểm tra.

**[Xem thử trên trình duyệt](https://duongbui234.github.io/chaoslab/)**, không cần cài gì. Đó là bản phát lại các lần chạy thật; muốn tự tay giết tiến trình thì chạy lab bằng Docker ở bên dưới.

Hoặc xem [video 3 phút](https://github.com/duongbui234/chaoslab/releases/latest/download/chaoslab-demo.mp4) quay từ hệ thống đang chạy.

![Đoán một lần, chạy lab và thấy khách bị trừ tiền ba lần; bật idempotency thì chỉ còn một lần](docs/lab.gif)

| Lab | Lỗi | Bài học |
|---|---|---|
| 1 | Cổng thanh toán trừ tiền xong nhưng trả lời quá trễ | Hết giờ chờ không có nghĩa là thất bại. Thử lại mà không có idempotency key là trừ tiền nhiều lần |
| 2 | Worker chết sau khi trừ tiền, trước khi commit | Inbox không cứu được, vì tiền nằm ngoài transaction. Key phải gửi tới chính cổng thanh toán |
| 3 | Order chết sau khi lưu đơn, trước khi gửi message | Không có outbox thì đơn kẹt mãi. Có outbox thì đổi "có lúc mất" lấy "có lúc trùng" |

Đọc thêm: bài viết [Worker chết sau khi trừ tiền: vì sao inbox không cứu được khách](docs/worker-chet-sau-khi-tru-tien.md), lý do của các quyết định trong [docs/adr](docs/adr), và [kịch bản demo](docs/demo.md) để trình bày trực tiếp.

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

Lệnh này chạy cả ba lab, in bảng và timeline từng bước. Thêm `run worker-crash` ở cuối để chỉ chạy một lab. Nó trả về mã lỗi khác 0 nếu bất kỳ ca nào không ra đúng kết quả bên dưới, kể cả khi ca không có bảo vệ tự nhiên đúng: lúc đó chính lab đang hỏng.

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

### Lab 3: Đơn hàng bị bỏ quên

Order lưu đơn vào database rồi gửi message cho worker. Lab giết order ở giữa hai việc đó.

| Ai chết | Bảo vệ | Lần trừ tiền | Trạng thái đơn |
|---|---|---|---|
| Không ai | không | 1 | `paid` |
| Order, đã lưu đơn, chưa gửi | không | 0 | **`pending` mãi mãi** |
| Order, đã lưu đơn, chưa gửi | outbox | 1 | `paid` |
| Relay, đã gửi, chưa đánh dấu | chỉ outbox | **2** | `paid` |
| Relay, đã gửi, chưa đánh dấu | outbox và inbox | 1 | `paid` |

Outbox là bảng nằm chung database với đơn hàng, nên đơn và message cần gửi được ghi trong một transaction. Relay đọc bảng đó rồi gửi. Cách này đổi "có lúc mất" lấy "có lúc trùng": trùng thì phía nhận tự chặn được bằng inbox, còn mất thì không ai biết mà sửa.

## Trace trong Jaeger

Trên trang web, mỗi lần chạy có link "Xem trace" mở Jaeger ở <http://localhost:16686>. Lab trong terminal không cần Jaeger.

Trace không thấy được cái chết. Span chỉ được gửi đi khi đã kết thúc, nên với worker bị giết ở lab 2, Jaeger chỉ còn lại một lần gọi Fakepay mồ côi, không rõ ai đã gọi. Vì vậy các tiến trình tự ghi nhật ký vào bảng `run_events`, ghi xong mới làm việc, và mọi timeline cùng kết luận đều đọc từ đó.

## Trang phát lại

Hệ thống thật cần Docker nên không đưa lên mạng được. Thay vào đó, mỗi lần `main` thay đổi, GitHub Actions chạy cả ba lab, ghi kết quả bằng `chaoslab record`, rồi dựng thành trang tĩnh trên GitHub Pages. Nếu có ca nào ra kết quả khác dự kiến thì không có bản ghi và trang giữ nguyên bản cũ.

```sh
docker compose --progress quiet run --rm -T --build lab record > web/public/runs.json
cd web && npm ci && npm run build:recorded && npm run e2e:recorded
```

## Các thành phần

```text
Lab 1   order ──► toxiproxy ──► fakepay
                  (giữ câu trả lời)

Lab 2   order ──► NATS ──► worker ──► fakepay
                          (bị giết)

Lab 3   order ──► outbox ──► relay ──► NATS ──► worker ──► fakepay
      (bị giết)            (bị giết)
```

Hàng đợi là NATS JetStream vì nó ack từng message và thời gian chờ giao lại là một con số dễ thấy, nên lab ngắn và rõ. Kafka commit theo offset nên câu chuyện sẽ khác.

`web` và `lab` là hai cách chạy cùng một hàm trong `internal/scenario`. Mọi thành phần ghi vào chung một PostgreSQL.

Order, relay và worker được dựng dậy bằng vòng lặp trong container, không phải `restart: always`: Docker chờ lâu gấp đôi sau mỗi lần chết liên tiếp, nên lab chạy càng nhiều sẽ càng chậm.

Phần Go là một binary với nhiều lệnh con, mỗi service một container. Giao diện là file tĩnh do Next.js xuất ra, được server Go phục vụ cùng chỗ với API nên không cần chạy thêm Node.

Một lần chạy chỉ dài một, hai giây. Vì vậy trang web chạy lab xong rồi mới phát lại chậm các sự kiện đã ghi, thay vì cập nhật trực tiếp.

| Thư mục | Vai trò |
|---|---|
| `web` | Giao diện: Next.js, React Flow |
| `cmd/chaoslab` | Các lệnh `run`, `record`, `web`, `order`, `relay`, `worker`, `fakepay`, `migrate` |
| `internal/web` | API chạy lab và phục vụ giao diện |
| `internal/order` | Nhận đơn, gọi cổng thanh toán, thử lại; hàng đợi, outbox, relay, worker, inbox và các điểm chết |
| `internal/fakepay` | Cổng thanh toán giả và sổ tiền; không chứa code tạo lỗi |
| `internal/scenario` | Tiêm lỗi, chạy lab, kiểm tra sổ sách; test và CLI dùng chung |
| `internal/run` | Công tắc pattern và điểm chết của mỗi lần chạy, truyền qua header |
| `internal/runlog` | Nhật ký sự kiện |
| `internal/tracing` | Gửi trace OpenTelemetry tới Jaeger |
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

Test Go chạy đúng ba lab ở trên. Toxiproxy và NATS được nhúng trong tiến trình test; order, relay và worker chạy bằng chính binary `chaoslab` trong tiến trình riêng để giết được thật. Ngoài ra có ca 10 request song song cùng key: khách chỉ được bị trừ một lần.

## Giới hạn đã biết

Đây là một lab để học và kiểm thử, không phải mẫu để đem chạy thật:

- Cổng thanh toán là đồ giả. Nó chưa từ chối khi cùng một key đi với số tiền khác.
- Tiến trình chết ở đúng những chỗ chọn trước. Lab cho thấy lỗi đã biết, không tìm ra lỗi chưa biết như Jepsen.
- Thời gian đo được không phải benchmark: mỗi lần chạy chỉ có một đơn hàng, và mọi bước đều ghi nhật ký đồng bộ.
- PostgreSQL và NATS đều chỉ có một node, và mọi service dùng chung một database.
- Chỉ chạy được một relay và một worker. Dòng đã gửi trong outbox chưa được dọn.

Những thứ còn thiếu: đối soát cho đơn `payment_unknown`, dead letter queue cho message thất bại quá 5 lần, backoff và jitter khi thử lại, lab về circuit breaker.

## Giấy phép

[MIT](LICENSE)

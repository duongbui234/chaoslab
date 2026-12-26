# Worker chết sau khi trừ tiền: vì sao inbox không cứu được khách

Một worker lấy đơn hàng từ hàng đợi, gọi cổng thanh toán trừ 250.000đ, rồi ghi vào database là đơn đã thanh toán. Nó chết đúng ở giữa hai việc đó.

Khách bị trừ tiền mấy lần?

Tôi dựng tình huống này bằng một hệ thống chạy thật: Go, NATS JetStream, PostgreSQL và một cổng thanh toán giả có sổ riêng. Worker chết thật bằng `os.Exit(137)`. Bạn có thể [xem phát lại từng bước trên trình duyệt](https://duongbui234.github.io/chaoslab/worker/) rồi quay lại đây.

## Không làm gì: hai lần

Worker chết nên không gửi ack. NATS chờ 2 giây, không thấy ack, và giao lại message cho worker vừa sống lại. Worker làm lại từ đầu, kể cả việc trừ tiền.

Hàng đợi không làm gì sai. Nó hứa giao message **ít nhất một lần**, và đã giữ đúng lời.

## Cách quen thuộc: inbox

Lời khuyên thường gặp là làm cho consumer idempotent bằng một bảng inbox. Trước khi làm, tra xem message này đã xử lý chưa. Làm xong thì ghi lại, trong cùng transaction với kết quả. Rút gọn thì code trông như sau:

```go
if done { // đã có trong inbox
	return nil
}
if err := payment.Send(ctx, order); err != nil { // trừ tiền
	return err
}

// <-- worker chết ở đây

return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
	// ghi inbox và cập nhật đơn, cùng commit hoặc cùng không
})
```

Bật inbox, chạy lại, giết worker ở đúng chỗ cũ. Khách vẫn bị trừ **hai lần**.

![Chỉ có inbox: khách vẫn bị trừ hai lần](img/lab-2-inbox.png)

Lý do nằm ở vị trí của cú chết. Dòng inbox chỉ tồn tại khi transaction commit, mà worker chết trước đó. Khi message được giao lại, inbox vẫn trống. Tiền thì khác: nó đã rời đi, ở một hệ thống không biết gì về transaction của bạn.

Ghi inbox trước rồi mới trừ tiền cũng không cứu được. Chết ở giữa thì đơn bị coi là đã xử lý trong khi tiền chưa hề trừ, và không ai làm lại nữa.

## Người duy nhất chặn được là cổng thanh toán

Transaction trong database của bạn không ôm được việc xảy ra ở công ty khác. Vậy thì chính công ty đó phải nhận ra hai lần gọi là một. Đó là việc của idempotency key: worker gửi kèm một key cố định cho đơn, và cổng thanh toán từ chối trừ tiền lần hai với cùng key.

```sql
INSERT INTO ledger (run_id, order_id, amount, idempotency_key)
VALUES ($1, $2, $3, $4)
ON CONFLICT (run_id, idempotency_key) DO NOTHING
```

Chạy lần thứ ba. Worker vẫn chết, NATS vẫn giao lại, cổng thanh toán vẫn bị gọi hai lần, nhưng khách chỉ bị trừ **một lần**. Lần gọi thứ hai còn có ích: nó trả lại kết quả cũ, nhờ đó worker ghi nốt được đơn thành `paid`.

## Vậy inbox có thừa không?

Không. Dời cú chết ra sau commit, ngay trước khi gửi ack:

| Worker chết lúc nào | Bảo vệ | Khách bị trừ |
|---|---|---|
| Đã trừ tiền, chưa commit | không | 2 lần |
| Đã trừ tiền, chưa commit | chỉ inbox | 2 lần |
| Đã trừ tiền, chưa commit | inbox và key | 1 lần |
| Đã commit, chưa ack | không | 2 lần |
| Đã commit, chưa ack | chỉ inbox | 1 lần |

Ở hai dòng cuối, inbox chặn ngay từ đầu, cổng thanh toán không bị gọi lần nào nữa. Mỗi thứ lo một phần: inbox bảo vệ những gì nằm trong database của bạn, như trừ kho hay cộng điểm; key bảo vệ những gì nằm ở bên ngoài.

Câu hỏi nên đặt ra khi thấy ai đó nói "consumer đã idempotent rồi" là: **idempotent với việc nào, và việc đó nằm ở đâu?**

## Trace không kể cho bạn nghe chuyện này

Tôi mở trace của lần chạy đầu tiên trong Jaeger, và không thấy worker chết. Span chỉ được gửi đi khi đã kết thúc, nên worker bị giết không để lại gì. Thứ còn lại là một lần gọi cổng thanh toán đứng một mình ở dòng cuối, không rõ ai đã gọi.

![Trace trong Jaeger: lần trừ tiền đầu tiên đứng một mình ở dòng cuối](../web/public/worker-crash-trace.png)

Nếu chỉ nhìn trace, sự cố này trông như một worker chạy bình thường. Vì vậy hệ thống có một nhật ký riêng, ghi xong mới làm việc, và timeline ở trên được vẽ từ đó.

## Những gì lab này không chứng minh

- Cổng thanh toán là đồ giả do tôi viết. Cổng thật có quy định riêng về key: giữ được bao lâu, xử lý thế nào khi cùng key mà khác số tiền. Hãy đọc tài liệu của họ.
- Worker chết ở đúng những chỗ được chọn trước. Lab cho thấy những lỗi đã biết, không đi tìm lỗi chưa biết.
- `os.Exit` giống một tiến trình bị kill, không giống mất điện hay hỏng đĩa.

## Tự thử

```sh
git clone https://github.com/duongbui234/chaoslab.git
cd chaoslab
docker compose run --rm --build lab run worker-crash
```

Lệnh này chạy đủ các ca trong bảng trên và báo lỗi nếu có ca nào ra khác. Code của worker nằm ở [worker.go](../internal/order/worker.go).

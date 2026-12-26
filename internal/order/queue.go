package order

import (
	"context"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	streamName   = "ORDERS"
	subject      = "orders.created"
	consumerName = "payment-worker"

	// ackWait là thời gian NATS chờ ack trước khi giao lại message. NATS không biết worker
	// đã chết; nó chỉ biết là chưa thấy ack. Mặc định là 30 giây, ở đây rút ngắn cho lab.
	ackWait = 2 * time.Second

	// maxDeliver chặn việc giao lại vô hạn. Quá số này NATS thôi giao và message nằm im
	// trong stream: chưa có dead letter queue.
	maxDeliver = 5
)

// OpenQueue tạo stream chứa đơn hàng nếu chưa có.
func OpenQueue(ctx context.Context, nc *nats.Conn) (jetstream.JetStream, error) {
	js, err := jetstream.New(nc)
	if err != nil {
		return nil, err
	}
	_, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:      streamName,
		Subjects:  []string{subject},
		Retention: jetstream.WorkQueuePolicy, // ack rồi thì xóa
		MaxAge:    time.Hour,
	})
	return js, err
}

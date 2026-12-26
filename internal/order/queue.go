package order

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"chaoslab/internal/run"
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

	// messageIDHeader mang ID mà inbox dùng để nhận ra message trùng. Cố ý không dùng
	// Nats-Msg-Id: với header đó NATS tự bỏ bản trùng, nhưng chỉ trong vòng 2 phút.
	// Relay chết lâu hơn thế thì bản trùng vẫn lọt, nên phía nhận không được dựa vào nó.
	messageIDHeader = "X-Message-Id"
)

var tracer = otel.Tracer("chaoslab/internal/order")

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

// message là một message chưa gửi: có thể gửi ngay, hoặc cất vào outbox để relay gửi sau.
type message struct {
	header http.Header
	body   []byte
}

func newMessage(ctx context.Context, cfg run.Config, o Order) (message, error) {
	body, err := json.Marshal(o)
	if err != nil {
		return message{}, err
	}
	h := http.Header{}
	h.Set(messageIDHeader, "order.created/"+o.ID)
	cfg.SetHeader(h)
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(h))
	return message{h, body}, nil
}

// publish gửi message và đợi NATS xác nhận đã lưu. Trace nối tiếp từ header của message,
// nên vẫn liền mạch dù message đã nằm trong outbox một lúc.
func publish(ctx context.Context, js jetstream.JetStream, m message) error {
	carrier := propagation.HeaderCarrier(m.header)
	ctx, span := tracer.Start(otel.GetTextMapPropagator().Extract(ctx, carrier), "send "+subject,
		trace.WithSpanKind(trace.SpanKindProducer))
	defer span.End()
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	_, err := js.PublishMsg(ctx, &nats.Msg{Subject: subject, Header: nats.Header(m.header), Data: m.body})
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Package tracing gửi trace OpenTelemetry tới Jaeger.
//
// Trace chỉ để xem chi tiết kỹ thuật. Timeline và kết luận của lab không dựa vào nó: span chỉ
// được gửi đi khi đã kết thúc, nên tiến trình bị giết không để lại dấu vết nào trong trace.
package tracing

import (
	"context"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

// Setup bật tracing nếu có OTEL_EXPORTER_OTLP_ENDPOINT. Chỉ tiến trình có startsTraces mới mở
// trace mới; các service khác chỉ nối tiếp trace có sẵn trong request. Vì vậy chạy lab trong
// terminal không cần Jaeger. Hàm trả về đẩy nốt các span còn lại trước khi thoát.
func Setup(ctx context.Context, service string, startsTraces bool) (flush func(), err error) {
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return func() {}, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	root := trace.NeverSample()
	if startsTraces {
		root = trace.AlwaysSample()
	}
	provider := trace.NewTracerProvider(
		trace.WithBatcher(exporter, trace.WithBatchTimeout(200*time.Millisecond)),
		trace.WithSampler(trace.ParentBased(root)),
		trace.WithResource(resource.NewSchemaless(semconv.ServiceName(service))),
	)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { slog.Warn("không gửi được trace", "err", err) }))
	return func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		provider.Shutdown(ctx)
	}, nil
}

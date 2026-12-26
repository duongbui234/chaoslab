-- +goose Up

-- Message cần gửi vào hàng đợi. Dòng ở đây được ghi trong cùng transaction với đơn hàng,
-- nên không bao giờ có đơn mà thiếu message, hay có message mà thiếu đơn.
CREATE TABLE outbox (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id     text        NOT NULL,
    order_id   text        NOT NULL,
    headers    jsonb       NOT NULL, -- gồm cả ID message, cấu hình lần chạy và trace
    payload    bytea       NOT NULL,
    attempts   int         NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at    timestamptz
);
CREATE INDEX outbox_unsent ON outbox (id) WHERE sent_at IS NULL;

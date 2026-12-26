-- +goose Up

-- Mọi bảng đều có run_id: mỗi lần chạy lab là một thế giới riêng,
-- nên không cần dọn dữ liệu và nhiều lần chạy có thể song song.

CREATE TABLE orders (
    run_id     text        NOT NULL,
    id         text        NOT NULL,
    amount     bigint      NOT NULL CHECK (amount > 0),
    status     text        NOT NULL CHECK (status IN ('pending', 'paid', 'payment_unknown')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, id)
);

-- Sổ của cổng thanh toán: mỗi dòng là một lần khách mất tiền. Chỉ thêm, không sửa.
CREATE TABLE ledger (
    id              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id          text        NOT NULL,
    order_id        text        NOT NULL,
    amount          bigint      NOT NULL CHECK (amount > 0),
    idempotency_key text, -- NULL khi idempotency tắt; các dòng NULL không bị coi là trùng nhau
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- Cố ý KHÔNG đặt UNIQUE trên order_id: nó sẽ che lỗi ngay cả khi idempotency tắt.
    UNIQUE (run_id, idempotency_key)
);

-- Nhật ký của lab, dùng để dựng timeline và kiểm tra lỗi có thật sự xảy ra không.
CREATE TABLE run_events (
    seq      bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id   text        NOT NULL,
    at       timestamptz NOT NULL DEFAULT clock_timestamp(),
    service  text        NOT NULL,
    order_id text, -- NULL nếu là sự kiện của cả lần chạy
    attempt  int,
    kind     text        NOT NULL
);
CREATE INDEX run_events_run_id_seq ON run_events (run_id, seq);

-- +goose Up

-- Các message worker đã xử lý xong. Dòng ở đây phải được ghi trong cùng transaction
-- với kết quả nghiệp vụ, nếu không hai thứ có thể lệch nhau.
CREATE TABLE inbox (
    run_id     text        NOT NULL,
    message_id text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, message_id)
);

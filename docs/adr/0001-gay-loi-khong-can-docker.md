# 1. Gây lỗi bằng Toxiproxy và điểm chết trong code, không điều khiển Docker

Ngày 26/12/2026. Trạng thái: đang dùng.

## Bối cảnh

Lab cần gây ra hai loại lỗi: mạng xấu, và tiến trình chết ở đúng một dòng code. Lỗi phải lặp lại được: cùng một ca luôn ra cùng một kết quả, nếu không thì không thể vừa dạy vừa kiểm thử bằng nó.

- Toxiproxy làm trễ hoặc cắt được kết nối TCP, nhưng chỉ thấy dòng byte. Nó không biết một message hay một transaction bắt đầu và kết thúc ở đâu.
- `docker kill` giết được tiến trình, nhưng ở một thời điểm ngẫu nhiên. Nó cũng đòi mount Docker socket vào container, [tương đương trao quyền root trên máy](https://cheatsheetseries.owasp.org/cheatsheets/Docker_Security_Cheat_Sheet.html).

## Quyết định

Lỗi mạng đi qua Toxiproxy, đặt giữa order và fakepay. Tiến trình chết bằng `os.Exit(137)` tại các điểm có tên trong code (`internal/order/crash.go`), ví dụ `after_charge`: đã trừ tiền, chưa commit.

Điểm chết nằm trong cấu hình của lần chạy, đi theo header của request và message. Tiến trình chỉ chết ở lần thử đầu tiên, và ghi vào nhật ký trước khi chết.

## Hệ quả

- Kết quả lặp lại được, không cần Docker socket, chạy được cả trong test Go.
- Nhìn từ NATS và PostgreSQL, `os.Exit` giống hệt một tiến trình bị kill: không ack, không commit, không chạy `defer`. Nó không mô phỏng được mất điện hay hỏng đĩa.
- Lab chỉ tìm ra lỗi ở những chỗ đã biết trước để đặt điểm chết. Muốn tìm lỗi chưa biết thì cần cách khác, như giết ngẫu nhiên nhiều lần.
- Service được dựng dậy bằng vòng lặp trong container. Đo thử với `restart: always`, Docker chờ 1, 2, 4 rồi 6 giây sau các lần chết liên tiếp, nên lab càng chạy càng chậm.

package scenario

import (
	"slices"
	"time"

	"chaoslab/internal/order"
	"chaoslab/internal/run"
	"chaoslab/internal/runlog"
)

// Lab là một bài thực hành: một câu chuyện và các ca để so sánh.
type Lab struct {
	ID    string
	Title string
	Intro string
	Cases []Case

	path    string                    // đường dẫn đặt hàng trên order service
	settled func([]runlog.Event) bool // hệ thống đã làm xong việc của lần chạy này chưa

	// giveUp khác 0 nghĩa là có ca mà đơn hàng kẹt lại và không bao giờ xong. Không thể chờ
	// tới lúc nó xong, nên im lặng lâu chừng này thì coi như không còn ai làm gì nữa.
	giveUp time.Duration
}

// Case là một lần chạy: có lỗi gì, pattern nào bật, và kết quả phải thấy.
type Case struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	LateResponse bool           `json:"lateResponse"`
	Crash        run.CrashPoint `json:"crash"`
	Inbox        bool           `json:"inbox"`
	Outbox       bool           `json:"outbox"`
	Idempotent   bool           `json:"idempotent"`
	Want         Want           `json:"-"`
}

type Want struct {
	Requests, Crashes, Charges int
	OrderStatus                string
}

// Mỗi lab phải có ca đối chứng không có lỗi, và ca có lỗi mà không có pattern nào.
// Ca sau bắt buộc phải ra sổ sách sai.
var Labs = []Lab{
	{
		ID:    "double-charge",
		Title: "LAB 1: CÂU TRẢ LỜI ĐẾN QUÁ TRỄ",
		Intro: "Khách đặt đúng một đơn 250.000đ. Cổng thanh toán trừ tiền ngay nhưng trả lời trễ.",
		path:  "/orders",
		// Order bỏ cuộc không có nghĩa là fakepay đã xong; đếm sổ quá sớm có thể bỏ sót một lần trừ tiền.
		settled: func(events []runlog.Event) bool {
			return count(events, runlog.AttemptStarted) == count(events, runlog.ChargeCreated, runlog.ChargeReplayed)
		},
		Cases: []Case{
			{
				ID: "control", Name: "đối chứng: không có lỗi",
				Want: Want{Requests: 1, Charges: 1, OrderStatus: order.StatusPaid},
			},
			{
				ID: "off", Name: "trả lời trễ, idempotency tắt", LateResponse: true,
				Want: Want{Requests: 3, Charges: 3, OrderStatus: order.StatusPaymentUnknown},
			},
			{
				ID: "on", Name: "trả lời trễ, idempotency bật", LateResponse: true, Idempotent: true,
				Want: Want{Requests: 3, Charges: 1, OrderStatus: order.StatusPaymentUnknown},
			},
		},
	},
	{
		ID:      "worker-crash",
		Title:   "LAB 2: WORKER BỊ GIẾT GIỮA CHỪNG",
		Intro:   "Worker lấy đơn từ hàng đợi, trừ tiền, rồi chết trước khi kịp báo đã xong.",
		path:    "/queued-orders",
		settled: queueDrained,
		Cases: []Case{
			{
				ID: "control", Name: "đối chứng: worker không chết",
				Want: Want{Requests: 1, Charges: 1, OrderStatus: order.StatusPaid},
			},
			{
				ID: "none", Name: "chết trước commit, không bảo vệ", Crash: run.CrashAfterCharge,
				Want: Want{Requests: 2, Crashes: 1, Charges: 2, OrderStatus: order.StatusPaid},
			},
			{
				ID: "inbox", Name: "chết trước commit, chỉ inbox", Crash: run.CrashAfterCharge, Inbox: true,
				Want: Want{Requests: 2, Crashes: 1, Charges: 2, OrderStatus: order.StatusPaid},
			},
			{
				ID: "key", Name: "chết trước commit, inbox và key", Crash: run.CrashAfterCharge, Inbox: true, Idempotent: true,
				Want: Want{Requests: 2, Crashes: 1, Charges: 1, OrderStatus: order.StatusPaid},
			},
			// Hai ca này cho thấy inbox thật ra bảo vệ được chỗ nào.
			{
				ID: "late-none", Name: "chết sau commit, không bảo vệ", Crash: run.CrashAfterCommit,
				Want: Want{Requests: 2, Crashes: 1, Charges: 2, OrderStatus: order.StatusPaid},
			},
			{
				ID: "late-inbox", Name: "chết sau commit, chỉ inbox", Crash: run.CrashAfterCommit, Inbox: true,
				Want: Want{Requests: 1, Crashes: 1, Charges: 1, OrderStatus: order.StatusPaid},
			},
		},
	},
	{
		ID:      "lost-message",
		Title:   "LAB 3: ĐƠN HÀNG BỊ BỎ QUÊN",
		Intro:   "Order lưu đơn xong thì chết, chưa kịp gửi message cho worker.",
		path:    "/queued-orders",
		settled: queueDrained,
		giveUp:  3 * time.Second, // lâu hơn ackWait, để không nhầm với lúc NATS đang chờ ack
		Cases: []Case{
			{
				ID: "control", Name: "đối chứng: không ai chết",
				Want: Want{Requests: 1, Charges: 1, OrderStatus: order.StatusPaid},
			},
			{
				ID: "off", Name: "order chết, không outbox", Crash: run.CrashBeforePublish,
				Want: Want{Crashes: 1, OrderStatus: order.StatusPending},
			},
			{
				ID: "on", Name: "order chết, có outbox", Crash: run.CrashBeforePublish, Outbox: true,
				Want: Want{Requests: 1, Crashes: 1, Charges: 1, OrderStatus: order.StatusPaid},
			},
			// Outbox không làm mất message nữa, nhưng có thể gửi trùng.
			{
				ID: "relay", Name: "relay chết, chỉ outbox", Crash: run.CrashAfterPublish, Outbox: true,
				Want: Want{Requests: 2, Crashes: 1, Charges: 2, OrderStatus: order.StatusPaid},
			},
			{
				ID: "relay-inbox", Name: "relay chết, outbox và inbox", Crash: run.CrashAfterPublish, Outbox: true, Inbox: true,
				Want: Want{Requests: 1, Crashes: 1, Charges: 1, OrderStatus: order.StatusPaid},
			},
		},
	},
}

// queueDrained: mọi message đã gửi đều được ack, outbox không còn gì chờ gửi, và tiến trình
// nào chết cũng đã sống lại (nó có thể còn việc dở phải làm tiếp).
func queueDrained(events []runlog.Event) bool {
	published := count(events, runlog.MessagePublished)
	return published > 0 && count(events, runlog.MessageAcked) == published &&
		count(events, runlog.OutboxSent) == count(events, runlog.OutboxSaved) &&
		count(events, runlog.ProcessStarted) == count(events, runlog.ProcessCrashed)
}

func Find(id string) (Lab, bool) {
	i := slices.IndexFunc(Labs, func(l Lab) bool { return l.ID == id })
	if i < 0 {
		return Lab{}, false
	}
	return Labs[i], true
}

func count(events []runlog.Event, kinds ...string) (n int) {
	for _, e := range events {
		if slices.Contains(kinds, e.Kind) {
			n++
		}
	}
	return n
}

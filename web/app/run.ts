// Kiểu dữ liệu của /api/runs và các phép tính thuần trên đó.

export type RunEvent = { seq: number; at: string; service: string; kind: string; attempt?: number };

export type Run = {
  case: { id: string; lateResponse: boolean; outbox: boolean };
  requests: number;
  charges: number;
  charged: number;
  amount: number;
  orderStatus: string;
  ok: boolean;
  ledger: { at: string; amount: number; key: string }[];
  events: RunEvent[];
  traceUrl?: string;
};

// Thời gian luôn tính bằng ms từ sự kiện đầu tiên của lần chạy.
export const msOf = (run: Run, at: string) => Date.parse(at) - Date.parse(run.events[0].at);
export const lengthOf = (run: Run) => msOf(run, run.events.at(-1)!.at);

// eventsUntil trả về các sự kiện đã xảy ra tới thời điểm now, kèm mốc ms.
export const eventsUntil = (run: Run | undefined, now: number) =>
  (run?.events ?? []).map((e) => ({ ...e, ms: msOf(run!, e.at) })).filter((e) => e.ms <= now);

export const money = (dong: number) => `${dong.toLocaleString("vi-VN")}đ`;

// Bản tĩnh trên GitHub Pages không có hệ thống nào phía sau. Nó phát lại các lần chạy thật đã
// ghi sẵn bằng lệnh "chaoslab record". Hai biến này được chốt lúc build; xem pages.yml.
export const recorded = process.env.NEXT_PUBLIC_RECORDED === "1";
export const basePath = process.env.NEXT_PUBLIC_BASE_PATH ?? "";

type Recording = { recordedAt: string; runs: Record<string, Record<string, Run>> };
let recording: Promise<Recording> | undefined;

export function loadRecording(): Promise<Recording> {
  recording ??= fetch(`${basePath}/runs.json`)
    .then((res) => {
      if (!res.ok) throw new Error(String(res.status));
      return res.json();
    })
    .catch(() => {
      recording = undefined; // đừng nhớ lỗi, để lần bấm sau được thử lại
      throw new Error("Không tải được bản ghi. Kiểm tra mạng rồi bấm lại.");
    });
  return recording;
}

export async function startRun(lab: string, id: string): Promise<Run> {
  if (recorded) return (await loadRecording()).runs[lab][id];
  let res: Response;
  try {
    res = await fetch("/api/runs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ lab, case: id }),
    });
  } catch {
    throw new Error("Không gọi được lab. Kiểm tra các container bằng “docker compose ps” rồi chạy lại.");
  }
  if (!res.ok) throw new Error(`Lab không chạy được: ${(await res.text()).trim()}`);
  return res.json();
}

// View là những gì khung bên phải cần vẽ tại một thời điểm. Mỗi lab tự dịch sự kiện của mình sang View.
export type Tone = "" | "wait" | "bad" | "good";
export type View = {
  nodes: { id: string; name: string; text: string; tone: Tone }[]; // một chuỗi, nối từ trái sang phải
  links: { label?: string; active: boolean }[]; // links[i] nối nodes[i] với nodes[i + 1]
  lanes: { name: string; bars?: Bar[]; marks?: Mark[] }[];
};
export type Bar = { from: number; to: number; look: "work" | "timeout" | "dead" | "waiting" | "held"; label?: string };
export type Mark = { at: number; label: string; charged: boolean };

type TimedEvent = RunEvent & { ms: number };

// Fakepay giống nhau ở mọi lab.
export function fakepayView(events: TimedEvent[]) {
  const marks = events
    .filter((e) => e.kind.startsWith("charge."))
    .map((e) => ({ at: e.ms, charged: e.kind === "charge.created", label: e.kind === "charge.created" ? "trừ tiền" : "bỏ qua" }));
  const charges = marks.filter((m) => m.charged).length;
  const tone: Tone = charges > 1 ? "bad" : charges === 1 ? "good" : "";
  return {
    node: { id: "fakepay", name: "Fakepay", text: charges ? `đã trừ tiền ${charges} lần` : "chưa trừ tiền", tone },
    lane: { name: "Fakepay ghi sổ", marks },
    label: marks.length ? `${marks.length} request` : undefined,
  };
}

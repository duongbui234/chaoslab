// Kiểu dữ liệu của /api/runs và các phép tính thuần trên đó.

export type CaseId = "control" | "off" | "on";

export type RunEvent = { seq: number; at: string; service: string; kind: string; attempt?: number };

export type Run = {
  case: { id: CaseId; lateResponse: boolean; idempotent: boolean };
  requests: number;
  charges: number;
  charged: number;
  amount: number;
  orderStatus: string;
  ok: boolean;
  ledger: { at: string; amount: number; key: string }[];
  events: RunEvent[];
};

export type Attempt = { n: number; start: number; end: number; outcome: string };
export type Handled = { ms: number; charged: boolean }; // một request mà fakepay đã xử lý

export type Story = { attempts: Attempt[]; handled: Handled[]; end: number };

export const msOf = (run: Run, at: string) => Date.parse(at) - Date.parse(run.events[0].at);

// story gom các sự kiện rời rạc thành những gì cần vẽ. Thời gian tính bằng ms từ sự kiện đầu tiên.
export function story(run: Run): Story {
  const time = (e: RunEvent) => msOf(run, e.at);
  const attempts = run.events
    .filter((e) => e.kind === "attempt.started")
    .map((started) => {
      const ended = run.events.find((e) => e.attempt === started.attempt && e.seq > started.seq)!;
      return { n: started.attempt!, start: time(started), end: time(ended), outcome: ended.kind };
    });
  const handled = run.events
    .filter((e) => e.kind.startsWith("charge."))
    .map((e) => ({ ms: time(e), charged: e.kind === "charge.created" }));
  return { attempts, handled, end: time(run.events.at(-1)!) };
}

export const money = (dong: number) => `${dong.toLocaleString("vi-VN")}đ`;

export async function startRun(id: CaseId): Promise<Run> {
  let res: Response;
  try {
    res = await fetch("/api/runs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ case: id }),
    });
  } catch {
    throw new Error("Không gọi được lab. Kiểm tra các container bằng “docker compose ps” rồi chạy lại.");
  }
  if (!res.ok) throw new Error(`Lab không chạy được: ${(await res.text()).trim()}`);
  return res.json();
}

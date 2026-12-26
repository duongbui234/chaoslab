import { useEffect, useRef, useState } from "react";
import { lengthOf, startRun, type Run } from "./run";

const reducedMotion = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

// Phát chậm để một lần chạy dài khoảng 5 giây. Lần chạy vài ms thì có chậm mấy cũng không thấy gì.
const slowdownOf = (run: Run) => Math.min(20, Math.max(1, Math.round(5000 / lengthOf(run))));

// useLab giữ kết quả các lần chạy và điều khiển việc phát lại.
export function useLab(lab: string) {
  const [runs, setRuns] = useState<Record<string, Run>>({});
  const [guesses, setGuesses] = useState<Record<string, number>>({});
  const [watched, setWatched] = useState<Record<string, true>>({}); // đã xem hết phần phát lại
  const [shown, setShown] = useState("");
  const [now, setNow] = useState(Infinity); // vị trí phát lại, tính bằng ms của lần chạy thật
  const [playing, setPlaying] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const bench = useRef<HTMLElement>(null);

  const run: Run | undefined = runs[shown];

  useEffect(() => {
    if (!playing || !run) return;
    const end = lengthOf(run);
    const slowdown = slowdownOf(run);
    let frame = 0;
    let began: number | undefined;
    const tick = (t: number) => {
      began ??= t;
      const ms = (t - began) / slowdown;
      if (ms >= end) return finish(shown);
      setNow(ms);
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [playing, run, shown]);

  function finish(id: string) {
    setPlaying(false);
    setNow(Infinity);
    setWatched((w) => ({ ...w, [id]: true }));
  }

  function replay(id: string) {
    if (reducedMotion()) return finish(id);
    setNow(0);
    setPlaying(true);
  }

  async function start(id: string) {
    setBusy(id);
    setError("");
    try {
      const result = await startRun(lab, id);
      setRuns((r) => ({ ...r, [id]: result }));
      setShown(id);
      replay(id);
      // Trên màn hình hẹp, phần sơ đồ nằm dưới các bước nên cần kéo tới đó.
      if (matchMedia("(max-width: 960px)").matches) bench.current?.scrollIntoView({ block: "start" });
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }

  function show(id: string) {
    setPlaying(false);
    setNow(Infinity);
    setShown(id);
  }

  return {
    runs, shown, run, now, playing, busy, error, bench, guesses,
    slowdown: run ? slowdownOf(run) : 1,
    locked: busy !== "" || playing,
    seen: (id: string): Run | undefined => (watched[id] ? runs[id] : undefined),
    guess: (id: string, n: number) => setGuesses((g) => ({ ...g, [id]: n })),
    start, show, replay, finish,
  };
}

export type LabState = ReturnType<typeof useLab>;

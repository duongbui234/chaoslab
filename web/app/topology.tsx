"use client";

import { Handle, Position, ReactFlow, type Edge, type Node, type NodeProps } from "@xyflow/react";
import { createContext, useContext, useMemo, useSyncExternalStore } from "react";
import type { Run, Story } from "./run";

type State = { text: string; tone: "" | "wait" | "bad" | "good" };
type ServiceId = "order" | "toxiproxy" | "fakepay";
type Service = Node<{ name: string; vertical: boolean }, "service">;

// Trạng thái đi qua context chứ không nằm trong node. Lúc phát lại nó đổi theo từng khung hình,
// mà React Flow gặp mảng node mới thì ẩn cả sơ đồ để đo lại kích thước.
const States = createContext({} as Record<ServiceId, State>);

function ServiceNode({ id, data }: NodeProps<Service>) {
  const state = useContext(States)[id as ServiceId];
  return (
    <div className="node" data-tone={state.tone}>
      <Handle type="target" position={data.vertical ? Position.Top : Position.Left} />
      <strong>{data.name}</strong>
      <span>{state.text}</span>
      <Handle type="source" position={data.vertical ? Position.Bottom : Position.Right} />
    </div>
  );
}

const nodeTypes = { service: ServiceNode };

const layout = (vertical: boolean): Service[] =>
  ([["order", "Order service"], ["toxiproxy", "Toxiproxy"], ["fakepay", "Fakepay"]] as const).map(([id, name], i) => ({
    id, type: "service", position: vertical ? { x: 0, y: i * 104 } : { x: i * 284, y: 0 }, data: { name, vertical },
  }));

const narrowQuery = "(max-width: 640px)";
const subscribe = (onChange: () => void) => {
  const media = matchMedia(narrowQuery);
  media.addEventListener("change", onChange);
  return () => media.removeEventListener("change", onChange);
};

// Sơ đồ vẽ cố định, không suy ra từ dữ liệu chạy: một service chết vẫn phải hiện trên sơ đồ.
export default function Topology({ run, story, now }: { run?: Run; story?: Story; now: number }) {
  const vertical = useSyncExternalStore(subscribe, () => matchMedia(narrowQuery).matches, () => false);

  const attempt = story?.attempts.findLast((a) => a.start <= now);
  const waiting = attempt !== undefined && now < attempt.end;
  const timeouts = story?.attempts.filter((a) => a.end <= now && a.outcome === "attempt.timed_out").length ?? 0;
  const handled = story?.handled.filter((h) => h.ms <= now) ?? [];
  const charges = handled.filter((h) => h.charged).length;
  const done = story !== undefined && now >= story.end;

  const nodes = useMemo(() => layout(vertical), [vertical]);
  const states: Record<ServiceId, State> = {
    order: done
      ? { text: `đơn: ${run!.orderStatus}`, tone: run!.orderStatus === "paid" ? "good" : "wait" }
      : waiting ? { text: `đang chờ, lần ${attempt.n}`, tone: "wait" } : { text: "chưa có đơn", tone: "" },
    toxiproxy: !run || run.case.lateResponse
      ? { text: "giữ câu trả lời 5 giây", tone: run ? "wait" : "" }
      : { text: "cho qua bình thường", tone: "" },
    fakepay: {
      text: charges ? `đã trừ tiền ${charges} lần` : "chưa trừ tiền",
      tone: charges > 1 ? "bad" : charges === 1 ? "good" : "",
    },
  };
  const edges: Edge[] = [
    { id: "a", source: "order", target: "toxiproxy", animated: waiting, label: timeouts ? `hết giờ ${timeouts} lần` : undefined },
    { id: "b", source: "toxiproxy", target: "fakepay", animated: waiting, label: handled.length ? `${handled.length} request` : undefined },
  ];

  return (
    <div className="topology" role="img" aria-label="Order service gọi Fakepay đi qua Toxiproxy">
      <States value={states}>
        <ReactFlow
          key={vertical ? "doc" : "ngang"} // đổi chiều thì canh khung lại từ đầu
          nodes={nodes}
          edges={edges}
          nodeTypes={nodeTypes}
          fitView
          forceColorMode="light"
          nodesDraggable={false}
          nodesConnectable={false}
          nodesFocusable={false}
          edgesFocusable={false}
          elementsSelectable={false}
          panOnDrag={false}
          zoomOnScroll={false}
          zoomOnPinch={false}
          zoomOnDoubleClick={false}
          preventScrolling={false}
        />
      </States>
    </div>
  );
}

"use client";

import { Handle, Position, ReactFlow, type Edge, type Node, type NodeProps } from "@xyflow/react";
import { createContext, useContext, useMemo, useSyncExternalStore } from "react";
import type { View } from "./run";

type Service = Node<{ name: string; vertical: boolean }, "service">;

// Trạng thái đi qua context chứ không nằm trong node. Lúc phát lại nó đổi theo từng khung hình,
// mà React Flow gặp mảng node mới thì ẩn cả sơ đồ để đo lại kích thước.
const States = createContext<View["nodes"]>([]);

function ServiceNode({ id, data }: NodeProps<Service>) {
  const state = useContext(States).find((n) => n.id === id);
  return (
    <div className="node" data-tone={state?.tone}>
      <Handle type="target" position={data.vertical ? Position.Top : Position.Left} />
      <strong>{data.name}</strong>
      <span>{state?.text}</span>
      <Handle type="source" position={data.vertical ? Position.Bottom : Position.Right} />
    </div>
  );
}

const nodeTypes = { service: ServiceNode };

const narrowQuery = "(max-width: 640px)";
const subscribe = (onChange: () => void) => {
  const media = matchMedia(narrowQuery);
  media.addEventListener("change", onChange);
  return () => media.removeEventListener("change", onChange);
};

// Sơ đồ là một chuỗi service cố định, không suy ra từ dữ liệu chạy: một service chết vẫn phải hiện.
export default function Topology({ nodes, links }: Pick<View, "nodes" | "links">) {
  const vertical = useSyncExternalStore(subscribe, () => matchMedia(narrowQuery).matches, () => false);
  const chain = nodes.map((n) => `${n.id}:${n.name}`).join("|");
  const flowNodes = useMemo((): Service[] => {
    const gap = chain.split("|").length > 3 ? 230 : 284; // khớp với độ rộng .node trong globals.css
    return chain.split("|").map((part, i) => {
      const [id, name] = part.split(":");
      return { id, type: "service", position: vertical ? { x: 0, y: i * 104 } : { x: i * gap, y: 0 }, data: { name, vertical } };
    });
  }, [chain, vertical]);
  const edges: Edge[] = links.map((link, i) => ({
    id: String(i), source: nodes[i].id, target: nodes[i + 1].id, animated: link.active, label: link.label,
  }));

  return (
    <div className="topology" data-count={nodes.length} role="img" aria-label={nodes.map((n) => n.name).join(" nối tới ")}>
      <States value={nodes}>
        <ReactFlow
          key={`${vertical} ${chain}`} // đổi chiều hay thêm bớt ô thì canh khung lại từ đầu
          nodes={flowNodes}
          edges={edges}
          nodeTypes={nodeTypes}
          fitView
          fitViewOptions={{ padding: 0.01 }}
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

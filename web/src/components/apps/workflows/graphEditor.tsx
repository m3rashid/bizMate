"use client";

import { SingleActionEditor } from "./actionEditor";
import { ConditionSetEditor } from "./conditionEditor";
import { actionLabel, actionOptions } from "./meta";
import { Button } from "@/components/lib/button";
import { IconButton } from "@/components/lib/iconButton";
import { Input } from "@/components/lib/input";
import { SingleSelectInput } from "@/components/lib/singleSelectInput";
import { cn } from "@/utils/helpers";
import { WorkflowAction, WorkflowGraph, WorkflowNode } from "@/utils/types";
import PlusIcon from "@heroicons/react/24/outline/PlusIcon";
import TrashIcon from "@heroicons/react/24/outline/TrashIcon";
import XMarkIcon from "@heroicons/react/24/outline/XMarkIcon";
import {
  Background,
  Connection,
  Controls,
  Edge,
  EdgeChangeset,
  Handle,
  MarkerType,
  MiniMap,
  Node,
  NodeChangeset,
  NodeProps,
  NodeTypes,
  Position,
  ReactFlow,
  ReactFlowProvider,
  useReactFlow,
} from "@xyflow/react";
import { ReactNode, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

const emptyGraph: WorkflowGraph = { nodes: [], edges: [] };
const nodeRfId = (index: number) => `node-${index}`;
const edgeRfId = (index: number) => `edge-${index}`;
const indexFromRfId = (id: string) => Number(id.split("-")[1]);

type CanvasNodeData = {
  label: string;
  typeLabel: string;
  join?: string;
};
type CanvasNode = Node<CanvasNodeData, "workflow">;
type CanvasEdge = Edge<Record<string, never>, "default">;

function WorkflowNodeView({ data, selected }: NodeProps<CanvasNode>) {
  return (
    <div
      className={cn(
        "bg-secondary/10 rounded-md border px-3 py-2 text-xs shadow-xs",
        selected ? "border-primary" : "border-cardBorder",
      )}
    >
      <Handle type="target" position={Position.Left} />
      <div className="max-w-40 truncate font-medium">{data.label}</div>
      <div className="text-disabled">
        {data.typeLabel}
        {data.join === "any" ? " · any" : ""}
      </div>
      <Handle type="source" position={Position.Right} />
    </div>
  );
}

const nodeTypes: NodeTypes = { workflow: WorkflowNodeView };

// Opening the details panel shrinks the canvas; re-fit so nodes stay in view.
function FitOnResize(props: { detailsOpen: boolean; children: ReactNode }) {
  const { fitView } = useReactFlow();
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    const frame = requestAnimationFrame(() => fitView({ padding: 0.2 }));
    return () => cancelAnimationFrame(frame);
  }, [props.detailsOpen, fitView]);
  return props.children;
}

// Layered layout for nodes that have no saved position: each dependency level
// is a column, nodes within a level stack vertically.
function layoutGraph(graph: WorkflowGraph): Array<{ x: number; y: number }> {
  const indexById = new Map<string, number>();
  graph.nodes.forEach((node, index) => {
    if (node.id && !indexById.has(node.id)) indexById.set(node.id, index);
  });
  const indegree = graph.nodes.map(() => 0);
  const outgoing: number[][] = graph.nodes.map(() => []);
  graph.edges.forEach((edge) => {
    const from = indexById.get(edge.from);
    const to = indexById.get(edge.to);
    if (from === undefined || to === undefined || from === to) return;
    outgoing[from].push(to);
    indegree[to]++;
  });

  const level = graph.nodes.map(() => 0);
  const queue = indegree
    .map((degree, index) => (degree === 0 ? index : -1))
    .filter((index) => index >= 0);
  while (queue.length) {
    const index = queue.shift() as number;
    for (const next of outgoing[index]) {
      level[next] = Math.max(level[next], level[index] + 1);
      indegree[next]--;
      if (indegree[next] === 0) queue.push(next);
    }
  }

  const rows = new Map<number, number>();
  return graph.nodes.map((_, index) => {
    const row = rows.get(level[index]) ?? 0;
    rows.set(level[index], row + 1);
    return { x: level[index] * 260, y: row * 130 };
  });
}

export function GraphEditor(props: {
  value?: WorkflowGraph;
  onChange: (graph: WorkflowGraph) => void;
  workspaceId: string;
  fieldSuggestions?: string[];
}) {
  const { t } = useTranslation();
  const graph = props.value ?? emptyGraph;
  const [nodes, setNodes] = useState<CanvasNode[]>([]);
  const [edges, setEdges] = useState<CanvasEdge[]>([]);
  const [selected, setSelected] = useState<{
    kind: "node" | "edge";
    index: number;
  } | null>(null);

  useEffect(() => {
    const positions = layoutGraph(graph);
    setNodes(
      graph.nodes.map((node, index) => ({
        id: nodeRfId(index),
        type: "workflow",
        position: node.position ?? positions[index],
        data: {
          label: node.id || `#${index + 1}`,
          typeLabel: actionLabel(t, node.type),
          join: node.join,
        },
      })),
    );
    const byId = new Map(graph.nodes.map((node, index) => [node.id, index]));
    setEdges(
      graph.edges.flatMap((edge, index) => {
        const from = byId.get(edge.from);
        const to = byId.get(edge.to);
        if (from === undefined || to === undefined) return [];
        return [
          {
            id: edgeRfId(index),
            source: nodeRfId(from),
            target: nodeRfId(to),
            markerEnd: { type: MarkerType.ArrowClosed },
            label: edge.when ? t("if") : undefined,
            animated: Boolean(edge.when),
          },
        ];
      }),
    );
  }, [graph, t]);

  function removeNodes(indexes: number[]) {
    const removedIds = new Set(
      indexes.map((index) => graph.nodes[index]?.id).filter(Boolean),
    );
    props.onChange({
      nodes: graph.nodes.filter((_, index) => !indexes.includes(index)),
      edges: graph.edges.filter(
        (edge) => !removedIds.has(edge.from) && !removedIds.has(edge.to),
      ),
    });
    setSelected(null);
  }

  function onNodesChange(changes: NodeChangeset<CanvasNode>) {
    setNodes((current) => changes.applyTo(current));
    const list = changes.toArray();
    const removed = list
      .filter((change) => change.type === "remove")
      .map((change) => indexFromRfId(change.id));
    if (removed.length) {
      removeNodes(removed);
      return;
    }
    const moved = list.filter(
      (change) =>
        change.type === "position" && !change.dragging && change.position,
    );
    if (moved.length) {
      props.onChange({
        ...graph,
        nodes: graph.nodes.map((node, index) => {
          const change = moved.find((item) => item.id === nodeRfId(index));
          return change && "position" in change && change.position
            ? { ...node, position: change.position }
            : node;
        }),
      });
    }
  }

  function onEdgesChange(changes: EdgeChangeset<CanvasEdge>) {
    setEdges((current) => changes.applyTo(current));
    const removed = changes
      .toArray()
      .filter((change) => change.type === "remove")
      .map((change) => indexFromRfId(change.id));
    if (removed.length) {
      props.onChange({
        ...graph,
        edges: graph.edges.filter((_, index) => !removed.includes(index)),
      });
      setSelected(null);
    }
  }

  function onConnect(connection: Connection) {
    const from = graph.nodes[indexFromRfId(connection.source)];
    const to = graph.nodes[indexFromRfId(connection.target)];
    if (!from?.id || !to?.id || from.id === to.id) return;
    if (graph.edges.some((edge) => edge.from === from.id && edge.to === to.id))
      return;
    props.onChange({
      ...graph,
      edges: [...graph.edges, { from: from.id, to: to.id }],
    });
  }

  function updateNode(index: number, node: WorkflowNode) {
    const previous = graph.nodes[index];
    const edges =
      previous.id === node.id
        ? graph.edges
        : graph.edges.map((edge) => ({
            ...edge,
            from: edge.from === previous.id ? node.id : edge.from,
            to: edge.to === previous.id ? node.id : edge.to,
          }));
    props.onChange({
      nodes: graph.nodes.map((item, i) => (i === index ? node : item)),
      edges,
    });
  }

  function addNode() {
    let n = graph.nodes.length + 1;
    while (graph.nodes.some((node) => node.id === `node-${n}`)) n++;
    const index = graph.nodes.length;
    props.onChange({
      ...graph,
      nodes: [...graph.nodes, { id: `node-${n}`, type: "notify", config: {} }],
    });
    setSelected({ kind: "node", index });
  }

  const selectedNode =
    selected?.kind === "node" ? graph.nodes[selected.index] : undefined;
  const selectedEdge =
    selected?.kind === "edge" ? graph.edges[selected.index] : undefined;
  const detailsOpen = selected !== null;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm text-disabled">
          {t("Drag nodes, connect handles to add edges, select for details.")}
        </p>
        <Button
          type="button"
          variant="simple"
          size="small"
          onClick={addNode}
          LeftIcon={<PlusIcon className="h-4 w-4" />}
        >
          {t("Add node")}
        </Button>
      </div>

      <div
        className={cn(
          "grid grid-cols-1 gap-3",
          detailsOpen && "lg:grid-cols-[1fr_360px]",
        )}
      >
        <ReactFlowProvider>
          <div className="border-cardBorder h-[560px] overflow-hidden rounded-md border">
            <FitOnResize detailsOpen={detailsOpen}>
              <ReactFlow
                nodes={nodes}
                edges={edges}
                nodeTypes={nodeTypes}
                proOptions={{ hideAttribution: true }}
                onNodesChange={onNodesChange}
                onEdgesChange={onEdgesChange}
                onConnect={onConnect}
                onNodeClick={(_, node) =>
                  setSelected({ kind: "node", index: indexFromRfId(node.id) })
                }
                onEdgeClick={(_, edge) =>
                  setSelected({ kind: "edge", index: indexFromRfId(edge.id) })
                }
                onPaneClick={() => setSelected(null)}
                fitView
              >
                <Background />
                <Controls />
                <MiniMap pannable zoomable />
              </ReactFlow>
            </FitOnResize>
          </div>
        </ReactFlowProvider>

        {detailsOpen ? (
          <div className="flex flex-col gap-3">
            {selectedNode ? (
              <div className="border-cardBorder flex flex-col gap-3 rounded-md border p-3">
                <div className="flex items-center justify-between gap-2">
                  <h4 className="text-sm font-semibold">{t("Node")}</h4>
                  <div className="flex items-center gap-1">
                    <Button
                      type="button"
                      variant="simple"
                      size="small"
                      aria-label={t("Remove node")}
                      onClick={() => removeNodes([selected!.index])}
                      LeftIcon={<TrashIcon className="h-4 w-4" />}
                    >
                      {t("Remove")}
                    </Button>
                    <IconButton
                      label={t("Close")}
                      onClick={() => setSelected(null)}
                      icon={<XMarkIcon className="h-5 w-5" />}
                    />
                  </div>
                </div>
                <Input
                  label={t("ID")}
                  value={selectedNode.id}
                  onChange={(e) =>
                    updateNode(selected!.index, {
                      ...selectedNode,
                      id: e.target.value.trim(),
                    })
                  }
                />
                <SingleSelectInput
                  name="node-type"
                  label={t("Type")}
                  value={selectedNode.type}
                  options={actionOptions(t, false)}
                  onChange={(value) =>
                    updateNode(selected!.index, {
                      ...selectedNode,
                      type: value as WorkflowNode["type"],
                      config: {},
                    })
                  }
                />
                <SingleSelectInput
                  name="node-join"
                  label={t("Join")}
                  value={selectedNode.join ?? "all"}
                  options={[
                    { value: "all", label: t("All incoming") },
                    { value: "any", label: t("Any incoming") },
                  ]}
                  onChange={(value) =>
                    updateNode(selected!.index, {
                      ...selectedNode,
                      join: value as "all" | "any",
                    })
                  }
                />
                <SingleActionEditor
                  action={{
                    type: selectedNode.type,
                    config: selectedNode.config ?? {},
                  }}
                  onChange={(action: WorkflowAction) =>
                    updateNode(selected!.index, {
                      ...selectedNode,
                      type: action.type,
                      config: action.config,
                    })
                  }
                  workspaceId={props.workspaceId}
                  fieldSuggestions={props.fieldSuggestions}
                />
              </div>
            ) : null}
  
            {selectedEdge ? (
              <div className="border-cardBorder flex flex-col gap-3 rounded-md border p-3">
                <div className="flex items-center justify-between gap-2">
                  <h4 className="text-sm font-semibold">{t("Edge")}</h4>
                  <div className="flex items-center gap-1">
                    <Button
                      type="button"
                      variant="simple"
                      size="small"
                      aria-label={t("Remove edge")}
                      onClick={() => {
                        props.onChange({
                          ...graph,
                          edges: graph.edges.filter(
                            (_, index) => index !== selected!.index,
                          ),
                        });
                        setSelected(null);
                      }}
                      LeftIcon={<TrashIcon className="h-4 w-4" />}
                    >
                      {t("Remove")}
                    </Button>
                    <IconButton
                      label={t("Close")}
                      onClick={() => setSelected(null)}
                      icon={<XMarkIcon className="h-5 w-5" />}
                    />
                  </div>
                </div>
                <div>
                  <p className="mb-1 text-sm font-medium">
                    {t("Run this edge only when")}
                  </p>
                  <ConditionSetEditor
                    value={selectedEdge.when ?? { match: "all", groups: [] }}
                    onChange={(value) =>
                      props.onChange({
                        ...graph,
                        edges: graph.edges.map((edge, index) =>
                          index === selected!.index
                            ? {
                                ...edge,
                                when: value.groups.length > 0 ? value : undefined,
                              }
                            : edge,
                        ),
                      })
                    }
                    fieldSuggestions={props.fieldSuggestions}
                    pathPrefix="edge"
                  />
                </div>
              </div>
            ) : null}
          </div>
        ) : null}
      </div>
    </div>
  );
}

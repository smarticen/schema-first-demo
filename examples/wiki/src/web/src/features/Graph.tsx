import {
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
} from "react";
import { useQuery } from "@connectrpc/connect-query";
import { Toggle, ToggleGroup } from "radix-ui";
import { spaceGraph } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { message, type WorkspaceProps } from "../app/workspace";
import { graphRequest, graphView } from "../data/graph";
import { useDelayed } from "../app/QuickFind";
import {
  type SimulationNodeDatum,
  forceSimulation,
  forceLink,
  forceManyBody,
  forceCollide,
  forceX,
  forceY,
} from "d3-force";

const palette = [
  "#2573db",
  "#079a7e",
  "#d97c22",
  "#8050cf",
  "#d74369",
  "#677585",
];
type GraphNode = SimulationNodeDatum &
  Pick<
    WorkspaceProps["info"]["pages"][number],
    "id" | "title" | "typeId" | "pageKey"
  > & { highlighted: boolean; label: string; halfWidth: number };
const zoomLevels: [string, number][] = [
  ["−", 0.8],
  ["+", 1.25],
  ["复位", 0],
];

// Keep the focus fixed. D3 mutates nodes and edges, so work on the visible
// projection only. Reserve label width for small graphs where all titles show.
export function layoutGraph(
  pages: ReturnType<typeof graphView>["pages"],
  edges: ReturnType<typeof graphView>["edges"],
  focus: string,
  compact: boolean,
) {
  const labelled = pages.length < 26;
  const nodes: GraphNode[] = pages.map((page) => {
    const chars = Array.from(page.title);
    const label =
      chars.length > 14 ? chars.slice(0, 13).join("") + "…" : page.title;
    return { ...page, label, halfWidth: 7 * Math.min(14, chars.length) };
  });
  const visible = new Map(nodes.map((node) => [node.id, node]));
  const center = visible.get(focus);
  if (center) {
    center.fx = 0;
    center.fy = 0;
  }
  const lines = edges.flatMap(([from, to, relation]) => {
    const source = from && visible.get(from);
    const target = to && visible.get(to);
    return source && target ? [{ source, target, relation }] : [];
  });
  const distance = labelled ? (compact ? 125 : 235) : compact ? 45 : 87;
  const radius = labelled
    ? (node: GraphNode) => Math.max(38, node.halfWidth + 12)
    : compact
      ? 13
      : 23;
  forceSimulation(nodes)
    .force(
      "edges",
      forceLink<GraphNode, (typeof lines)[number]>(lines).distance(distance),
    )
    .force("charge", forceManyBody().strength(labelled ? -620 : -90))
    .force(
      "collide",
      forceCollide<GraphNode>(radius).iterations(labelled ? 3 : 1),
    )
    .force("x", forceX().strength(labelled ? 0.035 : 0.1))
    .force("y", forceY().strength(0.18))
    .stop()
    .tick(150);
  const fit = Math.min(
    1,
    ...nodes.map(
      (node) => (410 - node.halfWidth) / Math.max(1, Math.abs(node.x ?? 0)),
    ),
    208 / Math.max(1, ...nodes.map((node) => Math.abs(node.y ?? 0))),
  );
  return { nodes, lines, fit };
}

// The SVG keeps an 860 x 510 viewBox even on a narrow screen. Its letterbox
// margins and display scale both belong to the screen-to-SVG transform.
function pointer(event: PointerEvent<SVGSVGElement>) {
  const matrix = event.currentTarget.getScreenCTM();
  if (!matrix) return;
  const point = new DOMPoint(event.clientX, event.clientY).matrixTransform(
    matrix.inverse(),
  );
  if (Number.isFinite(point.x) && Number.isFinite(point.y)) return point;
}

export default function Graph({ info, selected, groups, go }: WorkspaceProps) {
  const [focus, setFocus] = useState(selected),
    [inspect, pick] = useState(selected),
    [hidden, hide] = useState<string[]>([]),
    [filter, mode] = useState("全部"),
    [query, search] = useState(""),
    [hops, depth] = useState(1),
    [compact, density] = useState(false),
    [zoom, scale] = useState(1),
    [offset, pan] = useState<[number, number]>([0, 0]),
    drag = useRef<{ id: number; x: number; y: number } | null>(null);
  const [more, expand] = useState(0);
  const delayed = useDelayed(query.trim());
  const req = graphRequest(info.id, {
    focus,
    hops,
    hidden,
    query: delayed,
    more,
    highlight: filter,
  });
  const { data, error, isPending } = useQuery(spaceGraph, req, {
    gcTime: 0,
    retry: false,
    refetchInterval: 30_000,
  });
  const loading = isPending || query.trim() !== delayed;
  const { pages, edges, matching, highlighted } = useMemo(
    () => graphView(error || loading ? undefined : data),
    [data, error, loading],
  );
  const { nodes, lines, fit } = useMemo(
    () => layoutGraph(pages, edges, focus, compact),
    [edges, focus, compact, pages],
  );
  const marked = filter !== "全部";
  const markColor = filter === "来源冲突页" ? "var(--danger)" : "var(--warn)";
  const current = nodes.find((entry) => entry.id === inspect);
  const tabStop = current ?? nodes[0];
  const byID = useMemo(
    () => new Map(pages.map((page) => [page.id, page])),
    [pages],
  );
  const related = useMemo(
    () =>
      inspect
        ? edges.filter(([from, to]) => from === inspect || to === inspect)
        : [],
    [edges, inspect],
  );
  function reveal(node: GraphNode) {
    const x = (node.x ?? 0) * fit * zoom;
    const y = (node.y ?? 0) * fit * zoom;
    if (
      Math.abs(x + offset[0]) + node.halfWidth * fit * zoom > 414 ||
      Math.abs(y + offset[1]) + 35 * fit * zoom > 247
    )
      pan([-x, -y]);
  }
  function navigate(event: KeyboardEvent<SVGGElement>, index: number) {
    if (
      event.altKey ||
      event.ctrlKey ||
      event.metaKey ||
      event.shiftKey ||
      event.nativeEvent.isComposing
    )
      return;
    const last = nodes.length - 1;
    let next = index;
    switch (event.key) {
      case "ArrowLeft":
      case "ArrowUp":
        next = index === 0 ? last : index - 1;
        break;
      case "ArrowRight":
      case "ArrowDown":
        next = index === last ? 0 : index + 1;
        break;
      case "Home":
        next = 0;
        break;
      case "End":
        next = last;
        break;
      case "Enter":
      case " ":
        break;
      default:
        return;
    }
    event.preventDefault();
    const target = nodes[next];
    if (!target) return;
    pick(target.id);
    const group = event.currentTarget.parentElement;
    group?.querySelectorAll<SVGGElement>("g[data-id]")[next]?.focus();
    reveal(target);
  }
  function reset() {
    expand(0);
    pan([0, 0]);
    scale(1);
  }
  return (
    <article className="wide-container flex min-w-0 flex-col gap-4">
      <div className="bar">
        <h1>{focus ? "局部关系图" : "空间关系图"}</h1>
        <button className="btn btn-outline" onClick={() => go("overview")}>
          列表
        </button>
      </div>
      <div className="row">
        <input
          className="input"
          placeholder="搜索节点"
          type="search"
          aria-label="搜索节点"
          value={query}
          onChange={(event) => {
            search(event.target.value);
            reset();
          }}
        />
        <ToggleGroup.Root
          type="single"
          value={filter}
          onValueChange={(label) => {
            if (label) {
              mode(label);
              reset();
            }
          }}
          aria-label="高亮节点"
          className="flex flex-wrap gap-2"
        >
          {["全部", "孤岛页", "来源冲突页"].map((label) => (
            <ToggleGroup.Item
              key={label}
              value={label}
              className={
                "btn " + (filter === label ? "btn-primary" : "btn-outline")
              }
            >
              {label}
            </ToggleGroup.Item>
          ))}
        </ToggleGroup.Root>
        <Toggle.Root
          className="btn btn-outline"
          pressed={compact}
          onPressedChange={density}
        >
          {compact ? "展开" : "紧凑"}
        </Toggle.Root>
        {focus && (
          <>
            <button
              className="btn btn-outline"
              onClick={() => {
                setFocus("");
                reset();
              }}
            >
              全局
            </button>
            {[1, 2].map((level) => (
              <button
                className={
                  "btn " + (level === hops ? "btn-primary" : "btn-outline")
                }
                key={level}
                onClick={() => depth(level)}
              >
                {level} 跳
              </button>
            ))}
          </>
        )}
      </div>
      <div className="row">
        {groups.map((group, index) => (
          <button
            key={group.id}
            className="graph-type-pill aria-[pressed=false]:opacity-40"
            aria-pressed={!hidden.includes(group.id)}
            onClick={() =>
              hide(
                hidden.includes(group.id)
                  ? hidden.filter((key) => key !== group.id)
                  : [...hidden, group.id],
              )
            }
          >
            <i
              className="graph-dot"
              style={{ background: palette[index % 6] }}
            />
            {group.name}
          </button>
        ))}
        <small>
          {nodes.length} / {matching} 页 · {lines.length}{" "}
          条引用　实线为关联，虚线为正文引用
        </small>
        {marked && !loading && !error && (
          <small role="status" style={{ color: markColor }}>
            {highlighted > 0
              ? "已高亮 " +
                nodes.filter((n) => n.highlighted).length +
                " / " +
                highlighted +
                " 个" +
                filter
              : "当前范围没有" + filter}
          </small>
        )}
        {nodes.length < matching &&
          (req.limit < 300 ? (
            <button className="plain-action" onClick={() => expand(more + 30)}>
              再展开 {Math.min(30, matching - nodes.length)} 页
            </button>
          ) : (
            <small>请搜索节点或聚焦某页，查看其余关联。</small>
          ))}
      </div>
      <div className="graph-stage">
        {!nodes.length && (
          <div className="graph-empty" role={error ? "alert" : "status"}>
            {error
              ? message(error)
              : loading
                ? "加载中…"
                : "没有符合条件的页面"}
          </div>
        )}
        <svg
          className="graph-svg"
          role="group"
          aria-label="关系图节点"
          aria-description="用方向键切换节点，Home 和 End 跳到首尾，Tab 移到图谱操作"
          viewBox="0 0 860 510"
          onPointerDown={(event) => {
            if (drag.current || event.button !== 0) return;
            if (
              event.target instanceof Element &&
              event.target.closest("g[data-id]")
            )
              return;
            const point = pointer(event);
            if (!point) return;
            drag.current = {
              id: event.pointerId,
              x: point.x - offset[0],
              y: point.y - offset[1],
            };
            event.currentTarget.setPointerCapture(event.pointerId);
          }}
          onPointerMove={(event) => {
            const start = drag.current;
            if (!start || start.id !== event.pointerId) return;
            const point = pointer(event);
            if (point) pan([point.x - start.x, point.y - start.y]);
          }}
          onLostPointerCapture={(event) => {
            if (drag.current?.id === event.pointerId) drag.current = null;
          }}
          onWheel={(event) =>
            scale(
              Math.min(
                6,
                Math.max(0.3, zoom * (event.deltaY < 0 ? 1.15 : 0.86)),
              ),
            )
          }
        >
          <g
            transform={
              "translate(" +
              (430 + offset[0]) +
              "," +
              (255 + offset[1]) +
              ") scale(" +
              fit * zoom +
              ")"
            }
          >
            {lines.map(({ source, target, relation }, index) => (
              <line
                key={index}
                x1={source.x}
                y1={source.y}
                x2={target.x}
                y2={target.y}
                opacity={
                  highlighted && !source.highlighted && !target.highlighted
                    ? 0.35
                    : 1
                }
                strokeWidth={1.25}
                strokeDasharray={relation === "relation" ? undefined : "5 4"}
                stroke={
                  [source.id, target.id].includes(inspect)
                    ? "var(--accent)"
                    : "var(--border-strong)"
                }
              />
            ))}
            {nodes.map((node, index) => (
              <g
                key={node.id}
                data-id={node.id}
                data-highlighted={node.highlighted || undefined}
                opacity={
                  highlighted && !node.highlighted && node.id !== inspect
                    ? 0.36
                    : 1
                }
                className="cursor-pointer"
                transform={"translate(" + node.x + "," + node.y + ")"}
                onClick={() => pick(node.id)}
                role="button"
                tabIndex={node === tabStop ? 0 : -1}
                aria-label={
                  node.title + (node.highlighted ? " · " + filter : "")
                }
                aria-pressed={node.id === inspect}
                onFocus={(event) => {
                  if (event.currentTarget.matches(":focus-visible"))
                    reveal(node);
                }}
                onKeyDown={(event) => navigate(event, index)}
                onDoubleClick={() => go("WikiPage", node.pageKey)}
              >
                <title>
                  {node.title}
                  {node.highlighted ? " · " + filter : ""}
                </title>
                {node.highlighted && (
                  <circle
                    r={node.id === inspect ? 16 : 11}
                    fill="none"
                    stroke={markColor}
                    strokeWidth={2.5}
                  />
                )}
                <circle
                  r={node.id === inspect ? 12 : 7}
                  fill={
                    palette[
                      groups.findIndex((group) => group.id === node.typeId) % 6
                    ] || "#6d7891"
                  }
                />
                {(nodes.length < 26 ||
                  node === tabStop ||
                  zoom > 1.4 ||
                  (node.highlighted && highlighted <= 12)) && (
                  <text
                    textAnchor="middle"
                    y="30"
                    fontSize="13"
                    paintOrder="stroke"
                    stroke="var(--bg-subtle)"
                    strokeWidth={5}
                    strokeLinejoin="round"
                    fill="var(--fg)"
                  >
                    {node.label}
                  </text>
                )}
              </g>
            ))}
          </g>
        </svg>
        <div className="graph-zoom-bar">
          {zoomLevels.map(([label, value]) => (
            <button
              className="btn btn-outline"
              key={label}
              onClick={() => (value ? scale(zoom * value) : reset())}
            >
              {label}
            </button>
          ))}
        </div>
      </div>
      {current && (
        <section className="panel stack">
          <div className="bar">
            <strong>{current.title}</strong>
            {current.highlighted && (
              <span style={{ color: markColor }}>{filter}</span>
            )}
            <button
              onClick={() => {
                setFocus(inspect);
                search("");
                reset();
              }}
            >
              聚焦此页
            </button>
            <button
              className="btn btn-primary"
              onClick={() => go("WikiPage", current.pageKey)}
            >
              打开页面
            </button>
          </div>
          {related.slice(0, 30 + more).map(([from, to], index) => {
            const id = from === inspect ? to : from;
            const entry = id ? byID.get(id) : undefined;
            return (
              <button
                key={index}
                className="line"
                disabled={!entry}
                onClick={() => {
                  if (!entry) return;
                  pick(entry.id);
                  setFocus(entry.id);
                  hide(hidden.filter((k) => k !== entry.typeId));
                  search("");
                  reset();
                }}
              >
                {from === inspect ? "引用 →" : "被引用 ←"}{" "}
                {entry?.title || "失效链接"}
              </button>
            );
          })}
          {related.length > 30 + more && (
            <button className="plain-action" onClick={() => expand(more + 30)}>
              展开更多关联
            </button>
          )}
        </section>
      )}
    </article>
  );
}

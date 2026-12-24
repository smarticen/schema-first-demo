import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  forceSimulation,
  forceLink,
  forceManyBody,
  forceCollide,
  forceX,
  forceY,
} from "d3-force";
import { api } from "./api";
const palette = [
  "#2573db",
  "#079a7e",
  "#d97c22",
  "#8050cf",
  "#d74369",
  "#677585",
];
export default function Graph({ info, selected, groups, go, notify, open }) {
  const [focus, setFocus] = useState(selected),
    [inspect, pick] = useState(selected),
    [edges, links] = useState([]),
    [hidden, hide] = useState([]),
    [filter, mode] = useState("全部"),
    [query, search] = useState(""),
    [hops, depth] = useState(1),
    [compact, density] = useState(false),
    [zoom, scale] = useState(1),
    [offset, pan] = useState([0, 0]),
    drag = useRef();
  const { pages } = info;
  useEffect(() => {
    if (info.demo) {
      links(
        pages.flatMap((entry) =>
          (entry.relations || []).map((target) => [entry.id, target]),
        ),
      );
      return;
    }
    api("spaces/" + info.id + "/graph")
      .then((value) => {
        const keys = new Map(pages.map((entry) => [entry.page_key, entry.id]));
        links(
          (value.edges || []).map((edge) => [
            keys.get(edge.from_page_key),
            keys.get(edge.to_page_key),
          ]),
        );
      })
      .catch((error) => notify(error.message));
  }, [info]);
  const { nodes, lines } = useMemo(() => {
    const near = new Set([focus]);
    for (let step = 0; step < hops; step++) {
      const prev = new Set(near);
      for (const [from, to] of edges) {
        if (prev.has(from)) near.add(to);
        if (prev.has(to)) near.add(from);
      }
    }
    const nodes = pages
      .filter((entry) => {
        if (
          hidden.includes(entry.typeId) ||
          (focus && !near.has(entry.id)) ||
          !entry.title.toLowerCase().includes(query.toLowerCase())
        )
          return false;
        const related = edges.filter((edge) => edge.includes(entry.id));
        if (filter === "孤立页") return related.length === 0;
        if (filter === "冲突")
          return (
            related.some((edge) => edge.includes(undefined)) ||
            pages.some(
              (other) => entry.id !== other.id && other.title === entry.title,
            )
          );
        return true;
      })
      .map((entry) => ({ ...entry }));
    const ids = new Set(nodes.map((node) => node.id));
    const lines = edges
      .filter(([from, to]) => ids.has(from) && ids.has(to))
      .map(([source, target]) => ({ source, target }));
    const simulation = forceSimulation(nodes)
      .force(
        "edges",
        forceLink(lines)
          .id((node) => node.id)
          .distance(compact ? 45 : 87),
      )
      .force("charge", forceManyBody().strength(-90))
      .force("collide", forceCollide(compact ? 13 : 23))
      .force("x", forceX().strength(0.1))
      .force("y", forceY().strength(0.18))
      .stop();
    simulation.tick(150);
    return { nodes, lines };
  }, [edges, focus, hops, filter, hidden, query, compact, pages]);
  const current = pages.find((entry) => entry.id === inspect);
  const fit = Math.min(
    1,
    370 / Math.max(...nodes.map((node) => Math.abs(node.x))),
    220 / Math.max(...nodes.map((node) => Math.abs(node.y))),
  );
  function reset() {
    pan([0, 0]);
    scale(1);
  }
  return (
    <article className="wide-container stack">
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
          value={query}
          onChange={(event) => search(event.target.value)}
        />
        {["全部", "孤立页", "冲突"].map((label) => (
          <button
            key={label}
            className={
              "btn " + (filter === label ? "btn-primary" : "btn-outline")
            }
            onClick={() => mode(label)}
          >
            {label}
          </button>
        ))}
        <button className="btn btn-outline" onClick={() => density(!compact)}>
          {compact ? "展开" : "紧凑"}
        </button>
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
            {[1, 2, 3].map((level) => (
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
            className="graph-type-pill"
            style={{ opacity: hidden.includes(group.id) ? 0.4 : 1 }}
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
          {nodes.length} 页 · {lines.length} 条引用
        </small>
      </div>
      <div className="graph-stage">
        <svg
          className="graph-svg"
          viewBox="0 0 860 510"
          style={{ touchAction: "none" }}
          onPointerDown={(event) => {
            if (event.target.closest("g[data-id]")) return;
            drag.current = [
              event.clientX - offset[0],
              event.clientY - offset[1],
            ];
            event.currentTarget.setPointerCapture(event.pointerId);
          }}
          onPointerMove={(event) => {
            if (drag.current)
              pan([
                event.clientX - drag.current[0],
                event.clientY - drag.current[1],
              ]);
          }}
          onPointerUp={() => (drag.current = null)}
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
            {lines.map(({ source, target }, index) => (
              <line
                key={index}
                x1={source.x}
                y1={source.y}
                x2={target.x}
                y2={target.y}
                stroke={
                  [source.id, target.id].includes(inspect)
                    ? "var(--accent)"
                    : "var(--border-strong)"
                }
              />
            ))}
            {nodes.map((node) => (
              <g
                key={node.id}
                data-id={node.id}
                style={{ cursor: "pointer" }}
                transform={"translate(" + node.x + "," + node.y + ")"}
                onClick={() => pick(node.id)}
                onDoubleClick={() => go("wiki", node.id)}
              >
                <title>{node.title}</title>
                <circle
                  r={node.id === inspect ? 12 : 7}
                  fill={
                    palette[
                      groups.findIndex((group) => group.id === node.typeId) % 6
                    ] || "#6d7891"
                  }
                />
                {(nodes.length < 26 || node.id === inspect || zoom > 1.4) && (
                  <text
                    textAnchor="middle"
                    y="25"
                    fontSize="12"
                    fill="var(--fg)"
                  >
                    {node.title.slice(0, 14)}
                  </text>
                )}
              </g>
            ))}
          </g>
        </svg>
        <div className="graph-zoom-bar">
          {[
            ["−", 0.8],
            ["+", 1.25],
            ["复位", 0],
          ].map(([label, value]) => (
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
            <button
              onClick={() => {
                setFocus(inspect);
                reset();
              }}
            >
              聚焦此页
            </button>
            <button
              className="btn btn-primary"
              onClick={() => go("wiki", inspect)}
            >
              打开页面
            </button>
          </div>
          {edges
            .filter((edge) => edge.includes(inspect))
            .map(([from, to], index) => {
              const entry = pages.find(
                (page) => page.id === (from === inspect ? to : from),
              );
              return (
                <button
                  key={index}
                  className="line"
                  disabled={!entry}
                  onClick={() => pick(entry.id)}
                >
                  {from === inspect ? "引用 →" : "被引用 ←"}{" "}
                  {entry?.title || "失效链接"}
                </button>
              );
            })}
        </section>
      )}
    </article>
  );
}

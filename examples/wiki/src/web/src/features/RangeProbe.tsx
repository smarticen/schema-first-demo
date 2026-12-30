import { useState } from "react";
import type {
  OrderedSet,
  OrderedRange,
} from "@gen/metaschema/v1/metaschema_pb";
import { membership } from "../data/attributeValues";

type Props = { set: OrderedSet; range: OrderedRange };
export function RangeProbe({ set, range }: Props) {
  const [path, select] = useState(
    set.branches.length === 1 ? range.branchId : "",
  );
  const [member, choose] = useState("");
  const branch = set.branches.find((b) => b.id === path);
  const status = membership(set, range, path, member);
  return (
    <details className="range-probe">
      <summary>试选一个成员</summary>
      <div className="row">
        <label className="control">
          核对分支
          <select
            className="input"
            value={path}
            onChange={(e) => {
              select(e.target.value);
              choose("");
            }}
          >
            <option value="">请选择分支</option>
            {set.branches.map((b) => (
              <option key={b.id} value={b.id}>
                {b.label}
              </option>
            ))}
          </select>
        </label>
        <label className="control">
          核对成员
          <select
            className="input"
            disabled={!branch}
            value={member}
            onChange={(e) => choose(e.target.value)}
          >
            <option value="">请选择成员</option>
            {branch?.members.map((m) => (
              <option key={m.id} value={m.id}>
                {m.label}
              </option>
            ))}
          </select>
        </label>
      </div>
      {member && (
        <p role="status">
          {status === "inside" && "区间内。这里只核对清单范围。"}
          {status === "outside" &&
            "区间外。此段未覆盖该成员，仍需查阅其他声明。"}
          {status === "incomparable" && "不可比较。两个成员来自不同分支。"}
          {status === "unknown" && "暂不可判定。请重新选择有效的分支和成员。"}
        </p>
      )}
    </details>
  );
}

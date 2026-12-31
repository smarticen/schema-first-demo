import { select } from "./draftFields";
import { useState } from "react";
import type {
  OrderedSet,
  OrderedRange,
} from "@client/metaschema/v1/metaschema_pb";
import { membership } from "../data/attributeValues";

type Props = { set: OrderedSet; range: OrderedRange };
export function RangeProbe({ set, range }: Props) {
  const [path, setPath] = useState(
    set.branches.length === 1 ? range.branchId : "",
  );
  const [member, choose] = useState("");
  const branch = set.branches.find((b) => b.id === path);
  const status = membership(set, range, path, member);
  return (
    <details className="text-subtitle text-detail">
      <summary>试选一个成员</summary>
      <div className="row mt-row">
        {select(
          "核对分支",
          path,
          (next) => {
            setPath(next);
            choose("");
          },
          set.branches,
          { empty: "请选择分支" },
        )}
        {select("核对成员", member, choose, branch?.members, {
          empty: "请选择成员",
          disabled: !branch,
        })}
      </div>
      {member && (
        <p className="mt-row" role="status">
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

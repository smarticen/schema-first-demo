import { useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Check, ChevronRight, RefreshCw } from "lucide-react";
import {
  listCaseReviews,
  reviewCase,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import type { CaseReview } from "@gen/wiki/v1/wiki_pb";
import { message, type WorkspaceProps } from "../app/workspace";
import { useViewDelivery } from "../app/useViewDelivery";
import { locate, splitRef } from "./Raw";

const actionName: Record<string, string> = {
  create: "新建",
  update: "替换全文",
  append: "追加",
};

type CaseProps = Pick<WorkspaceProps, "space" | "open" | "refresh" | "notify">;

function Proposal({
  item,
  open,
  decide,
  busy,
}: Pick<CaseProps, "open"> & {
  item: CaseReview;
  decide(approve: boolean): void;
  busy: boolean;
}) {
  const proposal = item.proposal;
  const when = new Date(Number(item.submittedAt) * 1000).toLocaleString(
    "zh-CN",
  );
  const decline = (
    <button
      className="btn btn-danger"
      type="button"
      disabled={busy}
      onClick={() => decide(false)}
    >
      不采纳
    </button>
  );
  if (!proposal || item.stale)
    return (
      <div className="bar history-line">
        <span className="muted">{when} 的提案已失效，无法写入。</span>
        {decline}
      </div>
    );
  return (
    <details className="history-line case-proposal">
      <summary>
        <ChevronRight size={15} aria-hidden />
        <strong>{proposal.title || proposal.caseId}</strong>
        <span className="muted">
          {actionName[proposal.action]}到 {item.folder}
        </span>
      </summary>
      <div className="stack">
        <div className="muted">
          {item.agent} · {proposal.system} · {proposal.caseId} · {when}
        </div>
        {proposal.context && (
          <div>
            <strong>问题背景</strong>
            <p>{proposal.context}</p>
          </div>
        )}
        <div>
          <strong>解决方案</strong>
          <p>{proposal.solution}</p>
        </div>
        <div>
          <strong>原始依据</strong>
          {proposal.evidence.map((text, index) => {
            const ref = text.trim();
            const { id, version, anchor } = splitRef(ref);
            return version && anchor && /^[0-9a-f-]{36}$/i.test(id) ? (
              <p key={index}>
                <button
                  type="button"
                  className="text-link"
                  onClick={() => open({ kind: "来源", docs: [ref] })}
                >
                  查看原文 · {locate(anchor)}
                </button>
              </p>
            ) : (
              <p key={index}>{text}</p>
            );
          })}
        </div>
        <details className="muted">
          <summary>提交详情</summary>
          <p>事件编号　{proposal.eventId}</p>
          {proposal.baseVersion && <p>原始修订　{proposal.baseVersion}</p>}
        </details>
        <form
          className="stack"
          onSubmit={(event) => {
            event.preventDefault();
            decide(true);
          }}
        >
          <label className="check">
            <input type="checkbox" required />
            我已核对原件和解决方案，确认{actionName[proposal.action]}这份案例
          </label>
          <div className="row">
            <button className="btn btn-primary" type="submit" disabled={busy}>
              <Check size={15} /> 确认并写入
            </button>
            {decline}
          </div>
        </form>
      </div>
    </details>
  );
}

export function CaseInbox({ space, open, notify, refresh }: CaseProps) {
  const [afterId, move] = useState("");
  const visit = useViewDelivery();
  const inbox = useQuery(
    listCaseReviews,
    { spaceId: space.id, afterId },
    { gcTime: 0, refetchInterval: 30_000, refetchOnWindowFocus: "always" },
  );
  const review = useMutation(reviewCase, { gcTime: 0 });
  function decide(item: CaseReview, approve: boolean) {
    review.mutate(
      { id: item.id, spaceId: space.id, tag: item.tag, approve },
      {
        onSuccess: visit.present(() => {
          notify(approve ? "案例已写入文档库" : "已退回这份提案");
          if (approve) refresh();
        }),
        onSettled: visit.present(() => {
          void inbox.refetch();
        }),
      },
    );
  }
  const { data, error, isFetching } = inbox;
  return (
    <section aria-label="待核实案例" className="case-inbox">
      <div className="bar">
        <strong>待核实案例</strong>
        <button
          type="button"
          className="btn"
          aria-label="刷新待核实案例"
          disabled={isFetching || review.isPending}
          onClick={() => {
            review.reset();
            void inbox.refetch();
          }}
        >
          <RefreshCw size={14} />
        </button>
      </div>
      {(error || review.error) && (
        <p role="alert">{message(error || review.error)}</p>
      )}
      {!error && data && (
        <>
          {!data.items.length && <p className="muted">暂无待核实的案例</p>}
          {data.items.map((item) => (
            <Proposal
              key={item.id + item.tag}
              item={item}
              open={open}
              busy={review.isPending || isFetching}
              decide={(approve) => decide(item, approve)}
            />
          ))}
          {(afterId || data.nextId) && (
            <div className="row">
              {afterId && (
                <button className="btn" type="button" onClick={() => move("")}>
                  回到开头
                </button>
              )}
              {data.nextId && (
                <button
                  className="btn"
                  type="button"
                  onClick={() => move(data.nextId)}
                >
                  下一页
                </button>
              )}
            </div>
          )}
        </>
      )}
    </section>
  );
}

import { ui } from "@client/pages/actions";
import { CheckField, submitForm } from "../components/controls";
import { useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Check, ChevronRight, RefreshCw } from "lucide-react";
import {
  listCaseReviews,
  reviewCase,
} from "@client/wiki/v1/wiki-WikiService_connectquery";
import type { CaseReview } from "@client/wiki/v1/wiki_pb";
import { message, type WorkspaceProps } from "../app/workspace";
import { visibleData } from "../data/queryAccess";
import { useViewDelivery } from "../app/useViewDelivery";
import { caseActionLabels as actionName } from "@client/wiki/rules";
import { locate, splitRef } from "./Raw";

type CaseProps = Pick<WorkspaceProps, "space" | "open" | "refresh" | "notify">;

export function CaseInbox({ space, open, notify, refresh }: CaseProps) {
  const [afterId, move] = useState("");
  const { present } = useViewDelivery();
  const inbox = useQuery(
    listCaseReviews,
    { spaceId: space.id, afterId },
    { gcTime: 0, refetchInterval: 30_000, refetchOnWindowFocus: "always" },
  );
  const review = useMutation(reviewCase, { gcTime: 0 });
  const data = visibleData(inbox);
  const error = inbox.error || review.error;
  const busy = review.isPending || inbox.isFetching;
  function decide({ id, tag }: CaseReview, approve: boolean) {
    review.mutate(
      { id, spaceId: space.id, tag, approve },
      {
        onSettled: present((_, error) => {
          if (!error) {
            notify(approve ? "案例已写入文档库" : "已退回这份提案");
            if (approve) refresh();
          }
          void inbox.refetch();
        }),
      },
    );
  }
  function reload() {
    review.reset();
    void inbox.refetch();
  }
  function renderProposal(item: CaseReview) {
    const { proposal } = item;
    const key = item.id + item.tag;
    const when = new Date(Number(item.submittedAt) * 1000).toLocaleString(
      "zh-CN",
    );
    const decline = ui.danger("不采纳", () => decide(item, false), {
      disabled: busy,
    });
    if (!proposal || item.stale)
      return (
        <div key={key} className="bar history-line">
          <span className="muted">{when} 的提案已失效，无法写入。</span>
          {decline}
        </div>
      );
    const action = actionName[proposal.action];
    return (
      <details key={key} className="history-line case-proposal">
        <summary>
          <ChevronRight size={15} aria-hidden />
          <strong>{proposal.title || proposal.caseId}</strong>
          <span className="muted">
            {action}到 {item.folder}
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
              const linked = version && anchor && /^[0-9a-f-]{36}$/i.test(id);
              return (
                <p key={index}>
                  {linked
                    ? ui.link(`查看原文 · ${locate(anchor)}`, () =>
                        open({ kind: "来源", docs: [ref] }),
                      )
                    : text}
                </p>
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
            onSubmit={submitForm(() => decide(item, true))}
          >
            <CheckField required>
              我已核对原件和解决方案，确认{action}这份案例
            </CheckField>
            <div className="row">
              {ui.primary("确认并写入", "submit", {
                icon: Check,
                disabled: busy,
              })}
              {decline}
            </div>
          </form>
        </div>
      </details>
    );
  }

  return (
    <section aria-label="待核实案例" className="case-inbox">
      <div className="bar">
        <strong>待核实案例</strong>
        {ui.button(null, reload, {
          icon: RefreshCw,
          size: 14,
          "aria-label": "刷新待核实案例",
          disabled: busy,
        })}
      </div>
      {error && <p role="alert">{message(error)}</p>}
      {data && (
        <>
          {!data.items.length && <p className="muted">暂无待核实的案例</p>}
          {data.items.map(renderProposal)}
          {(afterId || data.nextId) && (
            <div className="row">
              {afterId && ui.button("回到开头", () => move(""))}
              {data.nextId && ui.button("下一页", () => move(data.nextId))}
            </div>
          )}
        </>
      )}
    </section>
  );
}

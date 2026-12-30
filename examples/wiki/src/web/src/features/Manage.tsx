import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Tabs, AlertDialog } from "radix-ui";
import { useBlocker, useBeforeUnload } from "react-router";
import "../styles/directEditing.css";
import { Check, RefreshCw } from "lucide-react";
import GovernanceHealth from "./GovernanceHealth";
import { CaseInbox } from "./CaseInbox";
import { useAppNavigation } from "@gen/pages/App";
import { SpaceForm, updateSpaceInput } from "@gen/pages/Space";
import {
  acceptInvitation,
  deleteSpace,
  updateSpace,
  inviteMember,
  issueAgentToken,
  listAgentTokens,
  revokeAgentToken,
} from "@gen/space/v1/space-SpaceService_connectquery";
import {
  retryFailedItems,
  triggerRefresh,
} from "@gen/refresh/v1/refresh-RefreshService_connectquery";
import {
  message,
  settingsTabs,
  type EditorDialog,
  type WorkspaceProps,
} from "../app/workspace";
import { Members } from "./Accounts";
import { ConfirmDelete, Confirmation } from "../components/ConfirmDelete";
import Blueprints, {
  Impact,
  pendingStatus,
  pendingSummary,
} from "./Blueprints";
import { SourceEditor, Sources, RemoveSource } from "./Sources";
import ClassificationEditor from "./Classification";
import { RawDrawer } from "./Raw";
import { stamp } from "../data/api";
import { activeRead, lostAccess, visibleData } from "../data/queryAccess";
import { historicalDetail, problemText } from "../data/problemText";

import { RunProgress, runState } from "./RunProgress";

const schedules: Record<string, string> = {
  manual: "仅手动更新",
  "0 * * * *": "每小时",
  "0 2 * * *": "每天 02:00",
  "0 2 * * 1": "每周一 02:00",
};
const scopes: Record<string, string> = {
  "wiki:read": "阅读知识页",
  "retrieval:read": "检索与查看原文",
  "case:create": "新建案例",
  "case:append": "追加案例",
  "case:update": "更新案例",
};

function Schedule({ space, info, refresh }: WorkspaceProps) {
  const [value, change] = useState(space.refreshSchedule || "manual");
  const update = useMutation(updateSpace, { onSuccess: refresh });
  if (!info.can(updateSpace)) return null;
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault();
        update.mutate(updateSpaceInput(space, { refreshSchedule: value }));
      }}
    >
      <label className="control">
        全局更新计划（服务器时区）
        <select
          className="input"
          value={value in schedules ? value : "custom"}
          onChange={(e) =>
            change(e.target.value === "custom" ? "" : e.target.value)
          }
        >
          {Object.entries(schedules).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
          <option value="custom">自定义时间</option>
        </select>
      </label>
      {!(value in schedules) && (
        <input
          className="input"
          value={value}
          required
          aria-label="自定义时间"
          placeholder="分 时 日 月 星期"
          onChange={(e) => change(e.target.value)}
        />
      )}
      {value !== space.refreshSchedule && (
        <button className="btn btn-outline" disabled={update.isPending}>
          保存计划
        </button>
      )}
      {update.error && <p role="alert">{message(update.error)}</p>}
    </form>
  );
}
function Updates(props: WorkspaceProps) {
  const { info, refresh, notify, go } = props;
  const onError = (e: unknown) => {
    refresh();
    notify(problemText(e, "refresh"));
  };
  const retry = useMutation(retryFailedItems, {
    onError,
    onSuccess: ({ queuedCount }) => {
      notify("已提交 " + queuedCount + " 项重试");
      refresh();
    },
  });
  const trigger = useMutation(triggerRefresh, {
    onError,
    onSuccess: ({ state }) => {
      notify(
        state === "running" ? "已提交更新，可以离开此页" : "更新记录已写入",
      );
      refresh();
    },
  });
  const busy = retry.isPending || trigger.isPending;
  return (
    <>
      <div className="bar">
        <Schedule {...props} />
        <div className="row">
          <button
            className="btn btn-outline"
            disabled={busy}
            onClick={() =>
              trigger.mutate({
                spaceId: info.id,
                fullRebuild: true,
                background: true,
              })
            }
          >
            全量重建
          </button>
          <button
            className="btn btn-primary"
            disabled={busy}
            onClick={() =>
              trigger.mutate({ spaceId: info.id, background: true })
            }
          >
            <RefreshCw size={15} />
            {busy ? "正在提交…" : "立即更新"}
          </button>
        </div>
      </div>
      {info.governance.pending.length > 0 && (
        <section>
          <h2>结构变更 · {pendingSummary(info.governance.pending)}</h2>
          {info.governance.pending.map((report) => (
            <details key={report.schemaId} className="history-line">
              <summary>
                {report.title} · {report.pageCount} 页 · {pendingStatus(report)}
              </summary>
              <Impact report={report} types={info.schemas} pages={info.pages} />
              <button
                className="plain-action"
                onClick={() => go("blueprints", report.schemaId)}
              >
                打开蓝图
              </button>
            </details>
          ))}
        </section>
      )}
      <div className="section-title bar">
        <h2>更新记录</h2>
        <button className="plain-action" onClick={refresh}>
          重新加载
        </button>
      </div>
      {!!info.progressError && (
        <p role="alert">更新记录暂时无法同步。请重新加载以核对进度。</p>
      )}
      {!info.progressError && info.runs.length === 0 && (
        <p className="muted">还没有刷新记录</p>
      )}
      {info.runs.map((run) => {
        const changes = info.governance.recentChanges.filter(
          (c) => c.runId === run.id,
        );
        return (
          <section className="history-line" key={run.id}>
            <div className="bar">
              <span aria-live={run.state === "running" ? "polite" : undefined}>
                {stamp(run.startedAt)} · {runState(run)}
              </span>
              <span className="muted">
                变更 {run.changedCount} 页
                {run.withdrawnCount > 0 &&
                  "（含撤回 " + run.withdrawnCount + " 页）"}{" "}
                · 失败 {run.failedCount} 项
                {run.publicationCount > 1 &&
                  " · 已发布 " + run.publicationCount + " 批"}
              </span>
              {!!run.failedCount && info.can(retryFailedItems) && (
                <button
                  className="btn btn-outline"
                  disabled={busy}
                  onClick={() =>
                    retry.mutate({ runId: run.id, background: true })
                  }
                >
                  重试失败项
                </button>
              )}
            </div>
            <RunProgress run={run} info={info} />
            {run.errorSummary && (
              <p role="alert">{historicalDetail(run.errorSummary)}</p>
            )}
            {run.state === "failed" && (
              <p className="muted">
                本轮没有发布新蓝图。已保存的目标仍保留，请先核对上方的变更和失败原因，再重试。
              </p>
            )}
            {!!changes.length && (
              <details>
                <summary>查看近期变更</summary>
                {changes.map((c, i) => (
                  <div className="line" key={i}>
                    {c.operation === "retract" ? (
                      <span>{c.pageKey}</span>
                    ) : (
                      <button
                        className="text-link"
                        onClick={() => go("WikiPage", c.pageKey)}
                      >
                        {info.pages.find((p) => p.pageKey === c.pageKey)
                          ?.title || c.pageKey}
                      </button>
                    )}
                    {c.reason}
                  </div>
                ))}
              </details>
            )}
          </section>
        );
      })}
    </>
  );
}
function Tokens(props: WorkspaceProps) {
  const { space, info, open } = props;
  const list = useQuery(listAgentTokens, { spaceId: space.id }, activeRead);
  const data = visibleData(list);
  const { error, refetch } = list;
  const revoke = useMutation(revokeAgentToken, {
    onSuccess: () => void refetch(),
  });
  return (
    <>
      <div className="bar">
        <a
          className="text-link"
          href="/mcp/tools"
          target="_blank"
          rel="noreferrer"
        >
          查看工具目录 ↗
        </a>
        <button
          className="btn btn-primary"
          disabled={!data}
          onClick={() => open({ kind: "创建接入凭证" })}
        >
          创建接入凭证
        </button>
      </div>
      <p className="muted">
        默认仅允许读取当前空间。案例写入单独授权，限指定文档目录。
      </p>
      {(error || revoke.error) && (
        <p role="alert">{message(error || revoke.error)}</p>
      )}
      {data?.tokens.map((t) => (
        <div key={t.id} className="history-line bar">
          <div>
            <strong>{t.label}</strong>{" "}
            {t.folderId &&
              " · " +
                (info.libraryDocs.find((f) => f.id === t.folderId)?.title ||
                  "原目录不可用")}
            <div className="muted">
              {t.scopes
                .filter((v) => v !== "case:review")
                .map((v) => scopes[v])
                .join("、")}
              {t.folderId &&
                (t.scopes.includes("case:review")
                  ? " · 由管理员核实"
                  : " · 由业务系统核实")}{" "}
              · {new Date(Number(t.expires) * 1000).toLocaleDateString("zh-CN")}{" "}
              到期
            </div>
          </div>
          <ConfirmDelete
            label="撤销"
            name={t.label}
            className="btn btn-danger"
            disabled={revoke.isPending}
            onDelete={() => revoke.mutate({ spaceId: space.id, tokenId: t.id })}
          />
        </div>
      ))}
      {data && !error && (
        <CaseInbox
          {...props}
          key={space.id + data.tokens.map((t) => t.id).join(",")}
        />
      )}
    </>
  );
}
function SpaceDetails({
  space,
  refresh,
}: Pick<WorkspaceProps, "space" | "refresh">) {
  // The generated form owns validation, field masks and the optimistic
  // version. Keep its original version while the user has local edits.
  const [baseline, remember] = useState<typeof space>();
  const [reset, setReset] = useState(0);
  const blocker = useBlocker(!!baseline);
  useBeforeUnload((e) => {
    if (baseline) {
      e.preventDefault();
      e.returnValue = true;
    }
  });
  const initial = baseline ?? space;
  function discard() {
    remember(undefined);
    setReset((n) => n + 1);
  }
  return (
    <section
      className="space-details"
      aria-label="空间资料"
      data-local={baseline ? "true" : undefined}
      onInputCapture={(event) => {
        const form = event.currentTarget.querySelector("form");
        if (!form) return;
        const values = new FormData(form);
        const changed =
          values.get("name") !== initial.name ||
          values.get("description") !== initial.description;
        remember(changed ? initial : undefined);
      }}
    >
      <SpaceForm
        key={JSON.stringify([reset, initial.id, String(initial.version)])}
        value={initial}
        className="space-paper"
        fields={["name", "description"]}
        labels={{ name: "空间名称", description: "空间介绍" }}
        placeholders={{ name: "空间名称", description: "添加空间介绍…" }}
        onCancel={discard}
        onSaved={() => {
          discard();
          refresh();
        }}
        submitLabel="保存空间"
      >
        {baseline &&
          (baseline.version !== space.version ? (
            <p role="alert">
              空间资料已有更新。请复制要保留的文字，取消后再编辑。
            </p>
          ) : (
            <small className="muted">未保存的修改</small>
          ))}
      </SpaceForm>
      <AlertDialog.Root
        open={blocker.state === "blocked"}
        onOpenChange={(v) => {
          if (!v) blocker.reset?.();
        }}
      >
        <Confirmation
          title="放弃未保存的空间修改？"
          name={initial.name}
          action="放弃并离开"
          onConfirm={() => {
            remember(undefined);
            blocker.proceed?.();
          }}
        />
      </AlertDialog.Root>
    </section>
  );
}

function Settings({ space, info, refresh, switchSpace }: WorkspaceProps) {
  const remove = useMutation(deleteSpace, {
    onSuccess() {
      switchSpace("");
      refresh();
    },
  });
  return (
    <>
      {info.can(updateSpace) ? (
        <SpaceDetails key={space.id} {...{ space, refresh }} />
      ) : (
        <div className="space-paper">
          <h2>{space.name}</h2>
          <p>{space.description || "暂无空间介绍"}</p>
        </div>
      )}
      <p className="muted">
        更新计划　{schedules[space.refreshSchedule] || space.refreshSchedule}
      </p>
      <div className="row">
        {info.can(deleteSpace) && (
          <ConfirmDelete
            className="btn btn-danger"
            name={space.name}
            label="删除空间"
            disabled={remove.isPending}
            onDelete={() => remove.mutate({ id: space.id })}
          />
        )}
      </div>
      {remove.error && <p role="alert">{message(remove.error)}</p>}
    </>
  );
}
export function Preferences(props: WorkspaceProps) {
  const { view, go } = props;
  const tabs = settingsTabs(useAppNavigation());
  return (
    <Tabs.Root
      value={view}
      onValueChange={go}
      className="wide-container settings stack"
      activationMode="manual"
    >
      <h1 className="doc-title">空间设置</h1>
      <Tabs.List aria-label="空间设置">
        {tabs.map(({ name, title }) => (
          <Tabs.Trigger key={name} value={name}>
            {name === "Space" ? "基本信息" : title}
          </Tabs.Trigger>
        ))}
      </Tabs.List>
      <Tabs.Content value={view} key={view} className="stack">
        {view === "Source" && <Sources key={props.selected} {...props} />}
        {view === "blueprints" && (
          <Blueprints key={props.selected} {...props} />
        )}
        {view === "governance" && <GovernanceHealth {...props} />}
        {view === "refresh" && <Updates {...props} />}
        {view === "members" && <Members {...props} />}
        {view === "tokens" && <Tokens {...props} />}
        {view === "Space" && <Settings {...props} />}
      </Tabs.Content>
    </Tabs.Root>
  );
}

function Grant({ info, open, refresh }: WorkspaceProps) {
  const [write, select] = useState(false);
  const [trusted, trust] = useState(false);
  const folders = info.libraryDocs.filter((i) => i.kind === "folder");
  // Observe the same list as the parent. A revoked key and a departed
  // administrator must not continue seeing a one-time plaintext result.
  const list = useQuery(
    listAgentTokens,
    { spaceId: info.id },
    {
      ...activeRead,
      enabled: false,
    },
  );
  const issue = useMutation(issueAgentToken, {
    gcTime: 0,
    async onSuccess() {
      refresh();
      await list.refetch();
    },
  });
  const issued = issue.data;
  const active =
    issued && visibleData(list)?.tokens.some((t) => t.id === issued.tokenId);
  const permitted = info.can(issueAgentToken);
  const revoked =
    !permitted ||
    lostAccess(list.error) ||
    (list.isSuccess && !list.isFetching && !active);
  useEffect(() => {
    if (issued && revoked) open(null);
  }, [issued, revoked, open]);
  if (!permitted || list.error)
    return <p role="alert">暂时无法确认凭证权限，请重新加载。</p>;
  if (issued && !active)
    return list.isFetching ? (
      <p role="status">正在核对凭证…</p>
    ) : (
      <p role="alert">凭证已失效或当前不可见。</p>
    );
  if (issue.data)
    return (
      <div className="stack">
        <strong>请妥善保存，凭证只显示一次</strong>
        <textarea
          className="input"
          aria-label="接入凭证"
          rows={3}
          value={issue.data.token}
          readOnly
          onFocus={(e) => e.target.select()}
        />
        <button className="btn btn-primary" onClick={() => open(null)}>
          <Check size={15} />
          完成
        </button>
      </div>
    );
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault();
        const f = new FormData(e.currentTarget);
        issue.mutate({
          spaceId: info.id,
          label: String(f.get("label")),
          folderId: String(f.get("folder") || ""),
          scopes: [
            ...f.getAll("scope").map(String),
            ...(write && !trusted ? ["case:review"] : []),
          ],
        });
      }}
    >
      <label className="control">
        凭证名称
        <input className="input" name="label" required autoComplete="off" />
      </label>
      <select
        className="input"
        aria-label="授权类型"
        value={write ? "write" : "read"}
        onChange={(e) => {
          select(e.target.value === "write");
          trust(false);
        }}
      >
        <option value="read">只读访问</option>
        <option value="write">指定目录写入案例</option>
      </select>
      {write && (
        <label className="control">
          文档目录
          <select className="input" name="folder" required>
            <option value="">
              {folders.length ? "请选择" : "请先在文档库新建文件夹"}
            </option>
            {folders.map((folder) => (
              <option key={folder.id} value={folder.id}>
                {folder.title}
              </option>
            ))}
          </select>
        </label>
      )}
      {Object.entries(scopes)
        .filter(([k]) => k.startsWith("case:") === write)
        .map(([k, v]) => (
          <label key={k} className="check">
            <input
              name="scope"
              type="checkbox"
              value={k}
              defaultChecked={!write}
            />
            {v}
          </label>
        ))}
      {write && (
        <>
          <label className="control">
            核实方式
            <select
              className="input"
              value={trusted ? "external" : "review"}
              onChange={(e) => trust(e.target.value === "external")}
            >
              <option value="review">管理员逐条核实 · 适合 AI 助手</option>
              <option value="external">由受托业务系统核实</option>
            </select>
          </label>
          {trusted ? (
            <label className="check">
              <input type="checkbox" required />
              该系统会独立核实解决方案和原件。请勿把此凭证交给生成模型。
            </label>
          ) : (
            <small className="muted">
              提案会出现在待核实案例中。确认前不会进入文档库或搜索结果。
            </small>
          )}
        </>
      )}
      {issue.error && <small role="alert">{message(issue.error)}</small>}
      <button className="btn btn-primary" disabled={issue.isPending}>
        生成凭证
      </button>
    </form>
  );
}

function Invitation({
  info,
  dialog,
  open,
  refresh,
  switchSpace,
  notify,
}: WorkspaceProps & { dialog: EditorDialog }) {
  const accept = useMutation(acceptInvitation, {
    onSuccess: ({ spaceId }) => {
      open(null);
      refresh();
      switchSpace(spaceId);
    },
  });
  const invite = useMutation(inviteMember, {
    onSuccess: () => {
      open(null);
      refresh();
      notify("已创建邀请");
    },
  });
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        if (dialog.kind === "接受邀请")
          accept.mutate({ token: String(data.get("token")) });
        else
          invite.mutate({
            spaceId: info.id,
            email: String(data.get("email")),
            role: String(data.get("role")),
          });
      }}
    >
      {dialog.kind === "接受邀请" ? (
        <label className="control">
          邀请码
          <input className="input" name="token" required />
        </label>
      ) : (
        <>
          <label className="control">
            邮箱
            <input className="input" name="email" type="email" required />
          </label>
          <select aria-label="成员权限" className="input" name="role">
            <option value="viewer">读者</option>
            {info.role === "owner" && (
              <>
                <option value="editor">编辑者</option>
                <option value="admin">管理员</option>
                <option value="owner">创建者</option>
              </>
            )}
          </select>
        </>
      )}
      {(accept.error || invite.error) && (
        <p role="alert">{message(accept.error || invite.error)}</p>
      )}
      <button
        className="btn btn-primary"
        disabled={invite.isPending || accept.isPending}
      >
        确定
      </button>
    </form>
  );
}
export function Editor(props: WorkspaceProps & { dialog: EditorDialog }) {
  const { dialog, open, refresh } = props;
  switch (dialog.kind) {
    case "编辑空间":
      return (
        <SpaceForm
          value={dialog.item}
          fields={["name", "description"]}
          submitLabel="保存"
          onSaved={() => {
            refresh();
            open(null);
          }}
        />
      );
    case "来源":
      return <RawDrawer {...props} docs={dialog.docs} />;
    case "原稿归类":
      return <ClassificationEditor {...props} item={dialog.item} />;
    case "移除来源":
      return <RemoveSource {...props} item={dialog.item} />;
    case "添加数据源":
      return <SourceEditor {...props} />;
    case "编辑来源":
      return <SourceEditor {...props} item={dialog.item} />;
    case "创建接入凭证":
      return <Grant {...props} />;
    default:
      return <Invitation {...props} />;
  }
}

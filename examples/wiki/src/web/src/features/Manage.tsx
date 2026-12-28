import { useState, type SubmitEvent } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Tabs } from "radix-ui";
import { useAppNavigation } from "@gen/pages/App";
import { SourceList } from "@gen/pages/Source";
import { SpaceDetail, SpaceForm } from "@gen/pages/Space";
import { WikiPageForm } from "@gen/pages/WikiPage";
import {
  acceptInvitation,
  deleteSpace,
  updateSpace,
  inviteMember,
  issueAgentToken,
} from "@gen/space/v1/space-SpaceService_connectquery";
import {
  createSource,
  updateSource,
  deleteSource,
  syncSource,
} from "@gen/source/v1/source-SourceService_connectquery";
import {
  retryFailedItems,
  triggerRefresh,
} from "@gen/refresh/v1/refresh-RefreshService_connectquery";
import {
  getRawAsset,
  getRawFile,
  readRawSource,
} from "@gen/retrieval/v1/retrieval-RetrievalService_connectquery";
import {
  message,
  settingsTabs,
  type EditorDialog,
  type WorkspaceInfo,
  type WorkspaceProps,
} from "../app/workspace";
import { Members } from "./Accounts";
import { ConfirmDelete } from "../components/ConfirmDelete";
import Blueprints from "./Blueprints";
import { api, stamp } from "../data/api";

export function Preferences({
  info,
  space,
  view: active,
  go,
  edit,
  open,
  notify,
  refresh,
  switchSpace,
}: WorkspaceProps) {
  const completed = () => {
    notify("操作完成");
    refresh();
  };
  const onError = (error: unknown) => notify(message(error));
  const sync = useMutation(syncSource, { onError, onSuccess: completed });
  const remove = useMutation(deleteSource, { onError, onSuccess: completed });
  const retry = useMutation(retryFailedItems, {
    onError,
    onSuccess: completed,
  });
  const trigger = useMutation(triggerRefresh, {
    onError,
    onSuccess: ({ state }) => {
      notify(
        state === "failed"
          ? "更新失败"
          : state === "running"
            ? "正在更新"
            : "操作完成",
      );
      refresh();
    },
  });
  const discard = useMutation(deleteSpace, {
    onError,
    onSuccess: () => {
      switchSpace("");
      refresh();
    },
  });
  const tabs = settingsTabs(useAppNavigation());
  return (
    <Tabs.Root
      value={active}
      onValueChange={(name) => go(name)}
      className="wide-container stack"
    >
      <h1>空间设置</h1>
      <Tabs.List aria-label="空间设置">
        {tabs.map(({ name, title }) => (
          <Tabs.Trigger key={name} value={name}>
            {name === "Space" ? "基本信息" : title}
          </Tabs.Trigger>
        ))}
      </Tabs.List>
      <Tabs.Content
        value={active}
        key={active}
        className="flex min-w-0 flex-col gap-4"
      >
        {active === "Source" && (
          <>
            <div className="bar">
              <h2>数据源 · {info.sources.length}</h2>
              {info.can(createSource) && (
                <button
                  className="btn btn-primary"
                  onClick={() => edit("Source")}
                >
                  添加数据源
                </button>
              )}
            </div>
            <SourceList
              items={info.sources}
              fields={["name", "syncCursor"]}
              className="stack list-none p-0"
              itemClassName="panel stack"
              actions={(item) => (
                <div className="row">
                  {info.can(updateSource) && (
                    <button
                      className="btn btn-outline"
                      onClick={() => edit("Source", item.id)}
                    >
                      编辑
                    </button>
                  )}
                  {info.can(syncSource) && (
                    <button
                      className="btn btn-outline"
                      disabled={sync.isPending}
                      onClick={() => sync.mutate({ id: item.id })}
                    >
                      同步
                    </button>
                  )}
                  {item.syncCursor && (
                    <button
                      className="btn btn-outline"
                      onClick={() => open({ kind: "来源", docs: [item.id] })}
                    >
                      原文与附件
                    </button>
                  )}
                  {info.can(deleteSource) && (
                    <ConfirmDelete
                      name={item.name}
                      className="btn btn-danger"
                      disabled={remove.isPending}
                      onDelete={() => remove.mutate({ id: item.id })}
                    />
                  )}
                </div>
              )}
            />
          </>
        )}
        {active === "blueprints" && (
          <Blueprints notify={notify} info={info} refresh={refresh} />
        )}
        {active === "refresh" && (
          <>
            <div className="row">
              <button
                className="btn btn-primary"
                disabled={trigger.isPending}
                onClick={() => trigger.mutate({ spaceId: space.id })}
              >
                立即更新
              </button>
              <button
                className="btn btn-outline"
                disabled={trigger.isPending}
                onClick={() =>
                  trigger.mutate({ spaceId: space.id, fullRebuild: true })
                }
              >
                全量重建
              </button>
            </div>
            <h2>更新记录</h2>
            {info.runs.map((run) => (
              <div className="panel stack" key={run.id}>
                <div>
                  {stamp(run.startedAt)} · {run.state} · {run.changedCount || 0}{" "}
                  页
                </div>
                {run.errorSummary}
                {!!run.failedCount && info.can(retryFailedItems) && (
                  <button
                    className="btn btn-outline"
                    disabled={retry.isPending}
                    onClick={() => retry.mutate({ runId: run.id })}
                  >
                    重试失败项
                  </button>
                )}
              </div>
            ))}
          </>
        )}
        {active === "members" && (
          <Members {...{ info, open, notify, refresh }} />
        )}
        {active === "tokens" && (
          <div className="row">
            <button
              className="btn btn-primary"
              onClick={() => open({ kind: "创建只读凭证" })}
            >
              创建只读凭证
            </button>
            <a href="/mcp/tools" target="_blank" rel="noreferrer">
              工具目录 ↗
            </a>
          </div>
        )}
        {active === "Space" && (
          <div className="panel stack">
            <SpaceDetail
              value={space}
              fields={["name", "description", "refreshSchedule"]}
            />
            <div className="row">
              {info.can(updateSpace) && (
                <button
                  className="btn btn-outline"
                  onClick={() => edit("Space", space.id)}
                >
                  编辑空间
                </button>
              )}
              {info.can(deleteSpace) && (
                <ConfirmDelete
                  name={space.name}
                  label="删除空间"
                  className="btn btn-danger"
                  disabled={discard.isPending}
                  onDelete={() => discard.mutate({ id: space.id })}
                />
              )}
            </div>
          </div>
        )}
      </Tabs.Content>
    </Tabs.Root>
  );
}

function citation(ref: string) {
  const [key = ref, anchor] = ref.split("#");
  const [id = key, version] = key.split("@");
  return { key, id, version, anchor };
}

function Source({
  doc,
  space,
  info,
  go,
  page,
}: Pick<WorkspaceProps, "space" | "info" | "go" | "page"> & { doc: string }) {
  const [showImage, setImage] = useState(false);
  const { key, id, version, anchor } = citation(doc);
  const source = info.sources.find((entry) => entry.id === id);
  const original = info.libraryDocs.find(
    (item) => item.id === (source?.config.document_id || id),
  );
  const figure = page?.markdownBody.match(
    /\]\((\/field\/[a-z]+-\d+\.svg)\)/,
  )?.[1];
  const raw = useQuery(
    readRawSource,
    { spaceId: space.id, sourceId: id, version, anchor },
    { enabled: !showImage },
  );
  const asset = useQuery(
    getRawAsset,
    { spaceId: space.id, assetId: id },
    { enabled: showImage && !figure },
  );
  const file = useQuery(
    getRawFile,
    { spaceId: space.id, fileId: id, version },
    { enabled: false },
  );
  const url = figure || asset.data?.signedUrl;

  async function download() {
    const result = await file.refetch();
    if (result.isSuccess) location.assign(result.data.downloadUrl);
  }

  return (
    <div className="stack">
      <strong>{original?.title || source?.name || key}</strong>
      {original && (
        <button
          className="btn btn-primary"
          onClick={() => go("library", original.id)}
        >
          打开文档库原稿
        </button>
      )}
      <div className="flex flex-wrap gap-3">
        <button
          className="btn btn-outline"
          aria-pressed={!showImage}
          onClick={() => setImage(false)}
        >
          原文
        </button>
        <button
          className="btn btn-outline"
          disabled={file.isFetching}
          onClick={download}
        >
          下载
        </button>
        <button
          className="btn btn-outline"
          aria-pressed={showImage}
          onClick={() => setImage(true)}
        >
          配图
        </button>
      </div>
      {file.error?.rawMessage}
      {showImage ? (
        url ? (
          <img src={url} alt="来源配图" />
        ) : (
          asset.error?.rawMessage
        )
      ) : (
        <div className="whitespace-pre-wrap">
          {raw.error?.rawMessage || raw.data?.content}
        </div>
      )}
    </div>
  );
}

// Keep the full citation as the option value, including unavailable revisions.
function sourceChoices(
  { sources, libraryDocs }: WorkspaceInfo,
  refs: string[] = [],
) {
  const names = new Map(libraryDocs.map((doc) => [doc.id, doc.title]));
  for (const source of sources) names.set(source.id, source.name);
  const pinned = new Set<string>();
  const choices = [...new Set(refs)].map((value) => {
    const { key, id, version, anchor } = citation(value);
    pinned.add(key);
    const name = names.get(id);
    const paragraph = anchor?.replace(/^p(\d+)$/, "第 $1 段");
    const label = [name, version?.slice(0, 8), paragraph]
      .filter(Boolean)
      .join(" · ");
    return { value, label: name ? label : value };
  });
  for (const { id, name, syncCursor } of sources) {
    if (syncCursor && !pinned.has(id) && !pinned.has(id + "@" + syncCursor))
      choices.push({ value: id, label: name });
  }
  return choices;
}

type FormDialog = Exclude<
  EditorDialog,
  {
    kind: "来源" | "新建页面" | "编辑页面" | "编辑空间";
  }
>;

function EditorFields({
  dialog,
  info,
}: Pick<WorkspaceProps, "info"> & { dialog: FormDialog }) {
  const [content, setContent] = useState(() =>
    dialog.kind === "编辑来源" ? (dialog.item.config.content ?? "") : "",
  );
  switch (dialog.kind) {
    case "添加数据源":
    case "编辑来源": {
      const item = dialog.kind === "编辑来源" ? dialog.item : undefined;
      const config = item?.config;
      const fields = Object.fromEntries(
        Object.entries(config ?? {}).filter(
          ([key]) =>
            !["asset", "content", "url", "version", "schema_id"].includes(key),
        ),
      );
      return (
        <>
          <label className="field">
            名称
            <input
              className="input"
              name="name"
              required
              defaultValue={item?.name}
            />
          </label>
          <label className="field">
            原文地址
            <input className="input" name="url" defaultValue={config?.url} />
          </label>
          <label className="field">
            资料版本
            <input
              className="input"
              name="version"
              defaultValue={config?.version}
            />
          </label>
          <label className="field">
            正文
            <textarea
              className="input"
              name="content"
              required
              rows={4}
              value={content}
              onChange={(event) => setContent(event.currentTarget.value)}
            />
          </label>
          <label className="field">
            属性 JSON
            <textarea
              className="input"
              name="fields"
              rows={4}
              defaultValue={JSON.stringify(fields)}
            />
          </label>
          <select
            aria-label="页面蓝图"
            name="schemaId"
            defaultValue={config?.schema_id}
            className="input"
          >
            <option value="">不使用蓝图</option>
            {info.schemas.map((schema) => (
              <option key={schema.id} value={schema.id}>
                {schema.title}
              </option>
            ))}
          </select>
          <label className="flex flex-wrap gap-3">
            导入正文
            <input
              type="file"
              accept=".txt,.md,.csv"
              onChange={async (event) => {
                const file = event.currentTarget.files?.[0];
                if (file) setContent(await file.text());
              }}
            />
          </label>
          <label className="flex flex-wrap gap-3">
            配图
            <input name="asset" type="file" accept="image/*" />
          </label>
        </>
      );
    }
    case "邀请成员":
      return (
        <>
          <label className="field">
            邮箱
            <input className="input" name="email" type="email" required />
          </label>
          <select aria-label="成员权限" className="input" name="role">
            <option value="viewer">读者</option>
            <option value="editor">编辑者</option>
            {info.role === "owner" && <option value="admin">管理员</option>}
          </select>
        </>
      );
    case "接受邀请":
      return (
        <label className="field">
          邀请码
          <input className="input" name="token" required />
        </label>
      );
    case "创建只读凭证":
      return (
        <label className="field">
          凭证名称
          <input className="input" name="label" required />
        </label>
      );
  }
}

export function Editor(props: WorkspaceProps & { dialog: EditorDialog }) {
  const { dialog, info, space, open, refresh, go, page } = props;
  if (dialog.kind === "编辑空间")
    return (
      <SpaceForm
        value={dialog.item}
        submitLabel="确定"
        onSaved={() => {
          refresh();
          open(null);
        }}
      />
    );
  if (dialog.kind === "新建页面" || dialog.kind === "编辑页面") {
    const item = dialog.kind === "编辑页面" ? dialog.item : undefined;
    return (
      <WikiPageForm
        scope={space.id}
        value={item}
        choices={{ sourceRefs: sourceChoices(info, item?.sourceRefs) }}
        submitLabel="确定"
        onSaved={(saved) => {
          refresh();
          go("WikiPage", saved.id);
        }}
      />
    );
  }
  if (dialog.kind === "来源")
    return (
      <div className="stack">
        {dialog.docs.length
          ? dialog.docs.map((doc) => (
              <Source
                info={info}
                go={go}
                page={page}
                key={doc}
                doc={doc}
                space={space}
              />
            ))
          : "暂无引用"}
      </div>
    );
  return <CustomEditor {...props} dialog={dialog} />;
}

function CustomEditor({
  notify,
  dialog,
  space,
  info,
  open,
  refresh,
  switchSpace,
}: WorkspaceProps & { dialog: FormDialog }) {
  const [error, fail] = useState("");
  const [busy, wait] = useState(false);
  const accept = useMutation(acceptInvitation);
  const invite = useMutation(inviteMember);
  const issue = useMutation(issueAgentToken, { gcTime: 0 });

  async function save(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    wait(true);
    const form = new FormData(event.currentTarget);
    const text = (name: string) => String(form.get(name) ?? "");
    try {
      switch (dialog.kind) {
        case "添加数据源":
        case "编辑来源":
          await api.editSource(
            space.id,
            form,
            dialog.kind === "编辑来源" ? dialog.item : undefined,
          );
          break;
        case "接受邀请": {
          const { spaceId } = await accept.mutateAsync({
            token: text("token"),
          });
          switchSpace(spaceId);
          break;
        }
        case "邀请成员":
          await invite.mutateAsync({
            spaceId: space.id,
            email: text("email"),
            role: text("role"),
          });
          notify("邀请邮件已发送");
          break;
        case "创建只读凭证":
          await issue.mutateAsync({
            spaceId: space.id,
            label: text("label"),
            scopes: ["wiki:read", "retrieval:read"],
          });
          return;
      }
      refresh();
      open(null);
    } catch (reason) {
      fail(message(reason));
    } finally {
      wait(false);
    }
  }
  if (issue.data) return <code>{issue.data.token}</code>;
  return (
    <form className="stack" onSubmit={save}>
      <EditorFields info={info} dialog={dialog} />
      {error && <small role="alert">{error}</small>}
      <button disabled={busy} className="btn btn-primary">
        {busy ? "保存中…" : "确定"}
      </button>
    </form>
  );
}

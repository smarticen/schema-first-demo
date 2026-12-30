import { SourcePaper } from "./SourcePaper";
import { FactForm } from "./FactForm";
import {
  appendDeclaration,
  sourceEvidence,
  changedEvidence,
} from "../data/facts";
import { useState } from "react";
import { useQuery, useMutation } from "@connectrpc/connect-query";
import { useMutation as useAction } from "@tanstack/react-query";
import { DropdownMenu as Menu } from "radix-ui";
import {
  CirclePause,
  Ellipsis,
  FileText,
  Layers,
  Plus,
  RefreshCw,
  Search,
} from "lucide-react";
import {
  createSource,
  updateSource,
  deleteSource,
  previewWithdrawal,
  describeConnector,
  syncSource,
  classifyDocument,
} from "@gen/source/v1/source-SourceService_connectquery";
import type { Source } from "@gen/source/v1/source_pb";
import { api, stamp } from "../data/api";
import { connectorRows } from "../data/connectorRows";
import type { WorkspaceProps } from "../app/workspace";
import { historicalDetail, problemText } from "../data/problemText";
import { Options } from "./BlueprintFields";
const providers: Record<string, string> = {
  help: "帮助文档",
  feishu: "飞书知识库",
  confluence: "KMS / Confluence",
  markdown: "手动导入文本",
};
const channels: Record<string, string> = {
  ...providers,
  library: "在线文档",
  file: "原始文件",
  reference: "参考材料",
};
const mirror = (item: Source) => !!item.config["@parent"];
const external = (item: Source) =>
  !mirror(item) && ["help", "feishu", "confluence"].includes(item.sourceType);
const original = (item: Source) =>
  ["library", "file", "reference"].includes(item.sourceType);
type Props = WorkspaceProps & { item: Source };

function Connector({ item, space, open, info }: Props) {
  const { data, error, isFetching } = useQuery(
    describeConnector,
    { spaceId: space.id, sourceId: item.id },
    {
      gcTime: 0,
      retry: false,
      refetchOnWindowFocus: "always",
      refetchInterval: 30_000,
    },
  );
  if (error) return <small role="alert">{problemText(error, "source")}</small>;
  if (!data || isFetching) return <small role="status">正在核对来源…</small>;
  const rows = connectorRows(item.id, info.sources, data.items);
  return (
    <div className="source-items">
      {data.issues.map((p, i) => (
        <div key={i} role="alert">
          {[p.externalId, historicalDetail(p.reason)]
            .filter(Boolean)
            .join(" · ")}
        </div>
      ))}
      {rows.map((doc) => (
        <button
          className="tree-link"
          key={doc.id}
          title={doc.label}
          disabled={!doc.ref}
          onClick={() => open({ kind: "来源", docs: [doc.ref] })}
        >
          <FileText size={14} />
          <span className="truncate">
            {doc.title} <small>{doc.label}</small>
          </span>
        </button>
      ))}
      {!rows.length && <small>暂无可查看的同步文档</small>}
    </div>
  );
}
function SourceRow(props: Props) {
  const { item, info, open, edit, notify, refresh } = props;
  const [expanded, toggle] = useState(
    () => item.id === props.selected && external(item),
  );
  const [inspection, inspect] = useState(0);
  const sync = useMutation(syncSource, {
    onSettled() {
      inspect((n) => n + 1);
    },
    onSuccess(res) {
      refresh();
      notify("已同步 " + res.syncedCount + " 项，刷新后应用到知识库");
    },
    onError: (e) => {
      notify(problemText(e, "source"));
      refresh();
    },
  });
  const root = external(item);
  const paused = item.config.paused === "true";
  const owned = !original(item) && !mirror(item);
  const readable = !root && !!item.syncCursor;
  const parent = info.sources.find((p) => p.id === item.config["@parent"]);
  return (
    <li>
      <div className="source-row">
        <button
          className="source-title"
          disabled={!root && !readable}
          onClick={() =>
            root
              ? toggle(!expanded)
              : open({ kind: "来源", docs: [item.id + "@" + item.syncCursor] })
          }
        >
          {root ? <Layers size={17} /> : <FileText size={17} />}
          <span className="truncate">
            {item.name}
            <small className="truncate">
              {parent?.name || channels[item.sourceType] || item.sourceType} ·{" "}
              {stamp(item.updatedAt)}
            </small>
          </span>
        </button>
        {paused && (
          <span className="status-label">
            <CirclePause size={14} />
            已暂停
          </span>
        )}
        {!root && !readable && <small>尚未同步</small>}
        {readable && info.can(classifyDocument) && (
          <button
            className="plain-action"
            onClick={() => open({ kind: "原稿归类", item })}
          >
            归类
          </button>
        )}
        {owned && (
          <Menu.Root>
            <Menu.Trigger
              className="icon-btn"
              aria-label={item.name + "的操作"}
            >
              <Ellipsis size={17} />
            </Menu.Trigger>
            <Menu.Portal>
              <Menu.Content className="popup" align="end" sideOffset={6}>
                {info.can(syncSource) && (
                  <Menu.Item
                    disabled={paused || sync.isPending}
                    onSelect={() => sync.mutate({ id: item.id })}
                  >
                    <RefreshCw size={15} />
                    立即同步
                  </Menu.Item>
                )}
                {info.can(updateSource) && (
                  <Menu.Item onSelect={() => edit("Source", item.id)}>
                    {root ? "连接设置" : "编辑来源"}
                  </Menu.Item>
                )}
                {info.can(deleteSource) && (
                  <Menu.Item
                    className="danger-text"
                    onSelect={() => open({ kind: "移除来源", item })}
                  >
                    移除来源
                  </Menu.Item>
                )}
              </Menu.Content>
            </Menu.Portal>
          </Menu.Root>
        )}
      </div>
      {expanded && <Connector key={inspection} {...props} />}
    </li>
  );
}

export function Sources(props: WorkspaceProps) {
  const { info, edit, selected, go } = props;
  const [filter, select] = useState(""),
    [text, set] = useState(""),
    [count, show] = useState(60);
  const all = info.sources
    .filter(
      (t) =>
        (!selected || t.id === selected) &&
        (!filter || t.sourceType === filter) &&
        t.name.toLowerCase().includes(text.toLowerCase()),
    )
    .sort((a, b) => Number(external(b)) - Number(external(a)));
  return (
    <>
      <div className="bar">
        {selected ? (
          <>
            <span>已定位到指定来源</span>
            <button className="plain-action" onClick={() => go("Source")}>
              查看全部来源
            </button>
          </>
        ) : (
          <>
            <label className="shelf-find">
              <Search size={15} />
              <input
                aria-label="查找来源"
                type="search"
                placeholder="查找来源或原件"
                value={text}
                onChange={(e) => set(e.target.value)}
              />
            </label>
            <select
              className="input"
              aria-label="来源类型"
              value={filter}
              onChange={(e) => select(e.target.value)}
            >
              <option value="">所有来源</option>
              <Options items={channels} />
            </select>
          </>
        )}
        {info.can(createSource) && (
          <button
            className="btn btn-primary push"
            onClick={() => edit("Source")}
          >
            <Plus size={15} />
            添加数据源
          </button>
        )}
      </div>
      <p className="muted">
        共 {all.length} 项。打开原件查看快照，在归类中指定要编入的页面和段落。
      </p>
      <ul className="source-list">
        {all.slice(0, count).map((item) => (
          <SourceRow key={item.id} item={item} {...props} />
        ))}
      </ul>
      {count < all.length && (
        <button className="plain-action" onClick={() => show(count + 60)}>
          显示更多
        </button>
      )}
    </>
  );
}
export function RemoveSource({ item, space, refresh, open }: Props) {
  const { data, error, isFetching } = useQuery(
    previewWithdrawal,
    { spaceId: space.id, sourceId: item.id },
    { gcTime: 0 },
  );
  const remove = useMutation(deleteSource, {
    onSuccess() {
      open(null);
      refresh();
    },
  });
  return (
    <div className="stack">
      <h3>{item.name}</h3>
      <p>
        移除后立即撤回相关证据并停用旧链接。如仅需暂停同步，请在来源设置中暂停。
      </p>
      {isFetching && <small role="status">正在核对撤回范围…</small>}
      {data && !error && !isFetching && (
        <>
          <p>
            当前可见范围内有 {data.documents} 份原件、{data.media} 个媒体、
            {data.entries} 条相关结论，影响 {data.pages} 个页面。
          </p>
          {external(item) && (
            <small>
              仅显示当前可查看的内容。移除连接时，系统会一并撤回该连接下的全部原件。
            </small>
          )}
          {data.affectedTitles.length > 0 && (
            <ul>
              {data.affectedTitles.map((t, i) => (
                <li key={i}>{t}</li>
              ))}
            </ul>
          )}
          <button
            className="btn btn-danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate({ id: item.id })}
          >
            确认移除并撤回
          </button>
        </>
      )}
      {(error || remove.error) && (
        <small role="alert">
          {problemText(error || remove.error, "source")}
        </small>
      )}
    </div>
  );
}
export function SourceEditor({
  info,
  item,
  open,
  notify,
  space,
  refresh,
}: WorkspaceProps & { item?: Source }) {
  const [kind, select] = useState(item?.sourceType || "markdown");
  const config = item?.config;
  const [body, write] = useState(config?.content || "");
  const [checked, confirmEvidence] = useState(() => sourceEvidence(body));
  const evidence = sourceEvidence(body);
  const review = changedEvidence(evidence, checked);
  const blocked =
    !["help", "feishu", "confluence"].includes(kind) &&
    (!body.trim() || review.length > 0);
  const [boundType, bind] = useState(config?.schema_id || "");
  const hasQuestions = info.governance.published.some(
    (t) => t.questions.length > 0,
  );

  const save = useAction({
    mutationFn: (form: FormData) => api.editSource(space.id, form, item),
    onSuccess() {
      refresh();
      open(null);
      notify("已保存。可在来源菜单同步原件，或直接运行全局刷新。");
    },
  });
  const choices =
    kind in providers ? providers : { ...providers, [kind]: kind };
  return (
    <form
      className="stack source-paper-form"
      aria-busy={save.isPending}
      inert={save.isPending}
      onSubmit={(e) => {
        e.preventDefault();
        const form = new FormData(e.currentTarget);
        if (blocked) return;
        if (form.has("content")) form.set("content", body);
        save.mutate(form);
      }}
    >
      <label className="control source-title">
        <input
          aria-label="名称"
          placeholder="来源名称"
          autoFocus
          name="name"
          defaultValue={item?.name}
          required
        />
      </label>
      <label className="control">
        类型
        <select
          className="input"
          name="type"
          value={kind}
          disabled={!!item}
          onChange={(e) => select(e.target.value)}
        >
          <Options items={choices} />
        </select>
      </label>
      {["help", "feishu", "confluence"].includes(kind) ? (
        <>
          <p className="muted">
            凭据由服务器保管。填写管理员分配给此空间的连接名与范围。
          </p>
          <label className="control">
            连接名
            <input
              className="input"
              name="connection"
              required
              defaultValue={config?.connection}
              readOnly={!!item}
            />
          </label>
          <label className="control">
            站点或空间标识
            <input
              className="input"
              name="root"
              defaultValue={config?.root}
              required
              readOnly={!!item}
            />
          </label>
          <label className="control">
            子目录范围
            <input
              className="input"
              name="prefix"
              defaultValue={config?.prefix}
              readOnly={!!item}
            />
          </label>
        </>
      ) : (
        <>
          {!item && !!info.governance.published.length && (
            <label className="control">
              归入页面类型
              <select
                className="input"
                value={boundType}
                name="boundType"
                onChange={(e) => bind(e.target.value)}
              >
                <option value="">自动判断</option>
                {info.governance.published.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.title}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label className="control">
            原文地址（可选）
            <input
              type="url"
              className="input"
              name="url"
              defaultValue={config?.url}
            />
          </label>
          <SourcePaper {...{ info, body, write }} />
          {review.length > 0 && (
            <section className="check-evidence" aria-label="重新核对依据">
              <strong>声明的依据已变化，请重新核对</strong>
              {review.map(({ ref, text, previous }) => (
                <div key={ref}>
                  <b>第 {ref.slice(1)} 段</b>
                  {previous && <p>原先选中 · {previous}</p>}
                  {text ? (
                    <p>现在指向 · {text}</p>
                  ) : (
                    <p>对应段落已移除或变成声明，请在上方重新选择。</p>
                  )}
                </div>
              ))}
              <button
                type="button"
                className="btn btn-outline"
                disabled={review.some((r) => !r.text)}
                onClick={() => confirmEvidence(evidence)}
              >
                确认当前依据
              </button>
            </section>
          )}
          {hasQuestions && (
            <details className="fact-compose">
              <summary>添加结构化声明</summary>
              <p className="muted">
                只登记原稿明确记录的值。转述、推测与摘要请保留为普通正文。
              </p>
              <FactForm
                key={boundType}
                info={info}
                original={{ body, boundType }}
                choose={(key, value, refs, range) => {
                  const next = appendDeclaration(body, key, value, refs, range);
                  const accepted = new Map(checked);
                  for (const [id, text] of sourceEvidence(next)) {
                    if (refs.includes(id) && !evidence.has(id))
                      accepted.set(id, text);
                  }
                  confirmEvidence(accepted);
                  write(next);
                  notify("已插入声明。保存来源后同步原件。");
                }}
              />
            </details>
          )}
          <label className="control">
            配图或动图
            <input
              type="file"
              name="asset"
              className="input"
              accept="image/png,image/jpeg,image/gif,image/webp"
            />
          </label>
          {config?.asset && (
            <label className="check">
              <input type="checkbox" name="removeAsset" />
              移除原有配图
            </label>
          )}
        </>
      )}
      {!!item && (
        <label className="check">
          <input
            type="checkbox"
            name="paused"
            defaultChecked={config?.paused === "true"}
          />
          暂停同步并保留已发布内容
        </label>
      )}
      {!item && (
        <p className="muted text-sm">
          同步内容将向本空间成员及获授权的 Agent
          开放。请确认你有权在此范围共享。
        </p>
      )}
      {save.error && <p role="alert">{problemText(save.error, "source")}</p>}
      <button disabled={save.isPending || blocked} className="btn btn-primary">
        保存来源
      </button>
    </form>
  );
}

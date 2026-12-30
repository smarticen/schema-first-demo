import { useMemo, useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import {
  Download,
  ExternalLink,
  FileText,
  Link2,
  Pause,
  Play,
  RotateCcw,
} from "lucide-react";
import {
  getRawAsset,
  getRawFile,
  readRawSource,
  shareMedia,
} from "@gen/retrieval/v1/retrieval-RetrievalService_connectquery";
import type {
  GetRawAssetResponse,
  ReadRawSourceResponse,
} from "@gen/retrieval/v1/retrieval_pb";
import { message, type WorkspaceProps } from "../app/workspace";
import { inKeyOrder, usePageTitles } from "../data/pageTitles";
import { activeRead, visibleData } from "../data/queryAccess";
import { ownerCaption } from "../data/orderDraft";
import { MotionImage } from "./MotionImage";
import { sheetTarget } from "../data/sheetPreview";
import { Cells, SheetControls, PageImage } from "./FileContents";

export function splitRef(ref: string) {
  const [key = "", anchor = ""] = ref.split("#", 2);
  const [id = "", version = ""] = key.split("@", 2);
  return { id, version, anchor, key };
}
const prefixes: Record<string, string> = {
  sheet: "工作表",
  page: "页",
  paragraph: "段落",
  slide: "幻灯片",
  block: "段落",
  row: "行",
  cell: "格",
  range: "范围",
  merge: "合并区域",
  part: "段",
  line: "行",
  section: "板块",
};
export function locate(value: string) {
  if (!value) return "";
  if (/^p\d+$/.test(value)) return "第 " + value.slice(1) + " 段";
  if (value.startsWith("field/")) return "属性记录";
  if (!value.includes("=")) return value;
  return Array.from(
    new URLSearchParams(value),
    ([k, v]) => (prefixes[k] ?? k) + " " + v,
  ).join(" · ");
}
type Props = Pick<WorkspaceProps, "info" | "go" | "notify">;
type AssetProps = Pick<Props, "info" | "notify"> & {
  item: string;
  asset?: GetRawAssetResponse;
  compact?: boolean;
  onSource?: () => void;
};

export function Asset({
  item,
  asset,
  info,
  notify,
  compact,
  onSource,
}: AssetProps) {
  const { id: assetId, version, anchor } = splitRef(item);
  const request = { spaceId: info.id, assetId, version };
  const [playing, play] = useState(
      () =>
        !!onSource &&
        !window.matchMedia("(prefers-reduced-motion: reduce)").matches,
    ),
    [bad, fail] = useState(false);
  const query = useQuery(getRawAsset, request, {
    ...activeRead,
    // A batched search already authorized this exact asset. Avoid a
    // duplicate initial lookup, while still reviewing it on focus and expiry.
    initialData: asset,
    staleTime: asset ? 30_000 : 0,
  });
  const share = useMutation(shareMedia, {
    onError: (e) => notify(message(e)),
    onSuccess: ({ url }) => {
      if (!url) notify("已撤销公开链接");
    },
  });
  const picture = visibleData(query);
  if (query.error || bad) return <small role="alert">图片不可访问</small>;
  if (!picture) return <small>加载图片…</small>;
  if (
    onSource &&
    (!anchor ||
      picture.anchor !== anchor ||
      picture.assetId !== assetId ||
      !version ||
      version !== picture.version)
  )
    return <small role="alert">图片与当前原件不匹配</small>;
  const { isAnimated, signedUrl, caption } = picture;
  function publish() {
    if (
      confirm(
        "获得公开链接的任何人都能查看此图片，之前的公开链接会失效。确认创建？",
      )
    )
      share.mutate({ ...request, enabled: true });
  }
  const url = share.data?.url && new URL(share.data.url, location.origin).href;
  return (
    <figure className={"asset " + (compact ? "compact" : "")}>
      <a target="_blank" href={signedUrl} rel="noreferrer">
        {isAnimated ? (
          <MotionImage
            key={signedUrl}
            picture={picture}
            playing={playing}
            onError={fail}
          />
        ) : (
          <img
            src={signedUrl}
            alt={caption || "来源插图"}
            onError={() => fail(true)}
            loading="lazy"
          />
        )}
      </a>
      <figcaption className="row">
        {caption && <span>{caption}</span>}
        {isAnimated && (
          <button className="plain-action" onClick={() => play(!playing)}>
            {playing ? <Pause size={14} /> : <Play size={14} />}
            {playing ? "暂停动图" : "播放动图"}
          </button>
        )}
        {onSource && (
          <button className="plain-action" onClick={onSource}>
            <FileText size={14} />
            {isAnimated ? "查看动图来源" : "查看图片来源"}
          </button>
        )}
        <a className="plain-action" download href={signedUrl}>
          <Download size={14} />
          原图
        </a>
        {!compact && info.can(shareMedia) && (
          <details>
            <summary>公开链接</summary>
            <div className="stack">
              <button
                disabled={share.isPending}
                onClick={publish}
                className="plain-action"
              >
                <Link2 size={14} />
                生成新链接
              </button>
              <button
                disabled={share.isPending}
                onClick={() => share.mutate({ ...request, enabled: false })}
                className="plain-action"
              >
                撤销此图的公开链接
              </button>
              {url && (
                <input
                  className="input"
                  aria-label="复制公开链接"
                  value={url}
                  readOnly
                  onFocus={(e) => e.target.select()}
                />
              )}
            </div>
          </details>
        )}
      </figcaption>
    </figure>
  );
}

function Excerpt({
  data,
  spreadsheet,
  anchor,
  info,
  notify,
  library,
}: Pick<Props, "info" | "notify"> & {
  data: ReadRawSourceResponse;
  anchor: string;
  library: boolean;
  spreadsheet: boolean;
}) {
  return (
    <section className="excerpt">
      {anchor && <div className="muted">{locate(data.locator || anchor)}</div>}
      {spreadsheet ? (
        <Cells key={data.version + "#" + anchor} content={data.content} />
      ) : (
        <div className="verbatim">{data.content}</div>
      )}
      {data.mediaIds.map((item) => (
        <Asset key={item} {...{ info, notify, item }} compact={library} />
      ))}
    </section>
  );
}
function LinkOut({ href }: { href: string }) {
  if (!/^https?:\/\//i.test(href)) return null;
  return (
    <a href={href} target="_blank" rel="noreferrer" className="plain-action">
      <ExternalLink size={14} />
      外部原文
    </a>
  );
}
function VisibleCitations({
  spaceId,
  keys,
  go,
}: Pick<Props, "go"> & { spaceId: string; keys: string[] }) {
  const titles = usePageTitles(spaceId, keys);
  const pages = inKeyOrder(keys, titles);
  if (!pages.length) return null;
  return (
    <details>
      <summary>
        {keys.length >= 30
          ? "引用本原件的页面 · 显示前 " + pages.length + " 页"
          : "被 " + pages.length + " 页引用"}
      </summary>
      {pages.map((page) => (
        <button
          className="tree-link"
          key={page.pageKey}
          onClick={() => go("WikiPage", page.pageKey)}
        >
          <FileText size={14} />
          {ownerCaption(page, pages)}
        </button>
      ))}
    </details>
  );
}

export function FilePreview({
  item,
  library = false,
  info,
  notify,
  go,
}: Props & { item: string; library?: boolean }) {
  const { id, version, anchor } = splitRef(item);
  const [focus, move] = useState(anchor);
  const [latest, compare] = useState(false);
  const { data: file, error } = useQuery(
    getRawFile,
    { spaceId: info.id, fileId: id, version: latest ? "" : version },
    {
      gcTime: 0,
      retry: false,
      refetchInterval: 30_000,
      refetchOnWindowFocus: "always",
    },
  );
  const target = useMemo(
    () =>
      file?.locations[0]?.locator.includes("range=") &&
      [
        "text/csv",
        "text/tab-separated-values",
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
      ].includes(file.mimeType)
        ? sheetTarget(file.locations, focus)
        : undefined,
    [file, focus],
  );
  const selection = target?.anchor ?? focus;
  const excerpt = useQuery(
    readRawSource,
    {
      spaceId: info.id,
      sourceId: id,
      version: file?.version ?? "",
      anchor: selection,
    },
    { enabled: !!file && !error, gcTime: 0, retry: false },
  );
  if (error || excerpt.error)
    return (
      <div className="stack">
        <p role="alert">
          {target?.field && !error ? "指定位置不可访问" : "原件不可访问"} ·{" "}
          {message(error ?? excerpt.error)}
        </p>
        {!error && target?.field && (
          <button className="plain-action" onClick={() => move("")}>
            返回表格
          </button>
        )}
      </div>
    );
  if (!file || !excerpt.data) return <p>正在打开原件…</p>;
  const selected = file.locations.find((x) => x.anchor === focus);
  const internal = info.libraryDocs.some((d) => d.id === id);
  const page =
    selected ??
    (focus
      ? file.locations.find((x) => x.locator === focus)
      : file.locations[0]);
  const marks = file.locations.flatMap((v) => v.mediaIds);
  return (
    <section className="file-preview stack">
      <div className="bar">
        <h2>{file.title}</h2>
        <a className="btn btn-outline" download href={file.downloadUrl}>
          <Download size={15} />
          下载{library ? "原件" : latest ? "最新版" : "此快照"}
        </a>
      </div>
      <div className="row secondary">
        <span>
          {file.filename} · {Math.ceil(Number(file.size) / 1024)} KB
        </span>
        {!library && <LinkOut href={file.originUrl} />}
        {!library && internal && (
          <button className="plain-action" onClick={() => go("library", id)}>
            <FileText size={15} />
            在文档库打开
          </button>
        )}
      </div>
      {!library && (
        <div className="stack">
          <small title={file.version}>
            {latest ? "最新原文" : version ? "引用快照" : "当前快照"} ·{" "}
            {file.version.slice(0, 14)}
          </small>
          {version && version !== file.latestVersion && (
            <button
              className="plain-action notice"
              onClick={() => {
                compare(!latest);
                move(latest ? anchor : "");
              }}
            >
              <RotateCcw size={15} />
              {latest ? "返回引用时的原文" : "原件有更新，查看最新全文"}
            </button>
          )}
        </div>
      )}
      {target && (
        <SheetControls
          key={file.version + "#" + selection}
          target={target}
          move={move}
        />
      )}
      {!target && file.locations.length > 0 && (
        <select
          className="input"
          aria-label="原文位置"
          value={focus}
          onChange={(e) => move(e.target.value)}
        >
          <option value="">显示全文</option>
          {focus && !selected && <option value={focus}>{locate(focus)}</option>}
          {file.locations.map((v) => (
            <option key={v.anchor} value={v.anchor}>
              {locate(v.locator || v.anchor)}　{v.preview.slice(0, 42)}
            </option>
          ))}
        </select>
      )}
      {page?.previewUrl && (
        <PageImage
          key={page.previewUrl}
          locations={file.locations}
          selected={page}
          move={move}
          label={locate(page.locator)}
        />
      )}
      <Excerpt
        {...{ info, notify, library }}
        data={excerpt.data}
        anchor={selection}
        spreadsheet={!!target}
      />
      {!selection &&
        marks.map((ref) => (
          <Asset key={ref} item={ref} {...{ info, notify }} compact={library} />
        ))}
      {!library && !!file.citedBy.length && (
        <VisibleCitations spaceId={info.id} keys={file.citedBy} go={go} />
      )}
    </section>
  );
}
export function RawDrawer({ docs, ...props }: Props & { docs: string[] }) {
  const refs = Array.from(new Set(docs));
  const [at, select] = useState(0);
  const current = refs[at];
  if (!current) return <p className="muted">暂无引用</p>;
  return (
    <div className="stack">
      {refs.length > 1 && (
        <label className="control">
          共 {refs.length} 处引用
          <select
            className="input"
            aria-label="选择引用"
            value={at}
            onChange={(e) => select(Number(e.target.value))}
          >
            {refs.map((v, i) => {
              // A cached library or source title may outlive its grant.
              // The current title is shown only by the checked preview.
              const { anchor } = splitRef(v);
              return (
                <option value={i} key={v}>
                  引用 {i + 1}
                  {/^p\d+$/.test(anchor) ? " · " + locate(anchor) : ""}
                </option>
              );
            })}
          </select>
        </label>
      )}
      <FilePreview key={current} item={current} {...props} />
    </div>
  );
}

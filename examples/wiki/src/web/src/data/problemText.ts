import { Code, ConnectError } from "@connectrpc/connect";
import { errorContracts } from "@gen/sdk";

const labels = new Map([
  ["err.meta_schema.not_found", "找不到这份页面蓝图，请重新加载页面类型。"],
  [
    "err.meta_schema.invalid_argument",
    "蓝图内容不完整，请核对页面类型、属性和板块。",
  ],
  [
    "err.meta_schema.version_conflict",
    "这份蓝图已有新修改，请先核对最新保存的内容。",
  ],
  ["err.source.not_found", "这份原件已移除或暂时无法访问。"],
  ["err.source.invalid_argument", "请核对来源名称、连接设置和原文内容。"],
  ["err.space.not_found", "该空间已移除或暂时无法访问。"],
  ["err.space.invalid_argument", "请核对空间名称和更新计划。"],
  ["err.space.version_conflict", "空间设置已有新修改，请重新加载后再试。"],
  ["err.wiki_page.not_found", "该页面已移除或暂时无法访问。"],
  ["err.wiki_page.invalid_argument", "页面内容不完整，请核对原文和引用。"],
  ["err.wiki_page.version_conflict", "该页面已有新修改，请重新加载后再试。"],
]);

// Error contracts may arrive as either an internationalization key or the
// generated reason. Keep business text separate from these machine identifiers.
const keys = new Map(errorContracts.map((c) => [c.reason, c.i18nKey]));

export function contractMessage(error: ConnectError) {
  const reason = error.metadata.get("X-Error-Reason") || "";
  const key = error.metadata.get("X-I18n-Key") || keys.get(reason);
  return key ? labels.get(key) : undefined;
}

type Area = "blueprint" | "refresh" | "source";

export function problemText(error: unknown, area: Area) {
  if (!(error instanceof ConnectError))
    return error instanceof Error ? error.message : String(error);
  const known = contractMessage(error);
  if (known) return known;
  switch (error.code) {
    case Code.Aborted:
      return area === "blueprint"
        ? "蓝图状态已改变，请先核对最新保存的内容。"
        : "资料已更新，请重新加载后再试。";
    case Code.NotFound:
      return area === "source"
        ? "这份原件已移除或暂时无法访问。"
        : "找不到对应内容，请重新加载。";
    case Code.InvalidArgument:
      return error.rawMessage || "请检查填写的内容。";
    case Code.PermissionDenied:
      return "当前账号没有执行此操作的权限。";
    case Code.Unauthenticated:
      return "登录已过期，请重新登录。";
    case Code.Unavailable:
    case Code.DeadlineExceeded:
      return "暂时无法确认结果。请在网络恢复后先核对最新状态。";
    case Code.Internal:
    case Code.Unknown:
      return "暂时无法完成这项操作，请稍后重试。";
    default:
      return error.rawMessage || "操作未完成，请重新核对。";
  }
}

// Earlier runs stored a formatted transport error in their history. Extract
// its display text only. This is never used to infer success or retry policy.
export function historicalDetail(detail: string) {
  return detail.replace(
    /error: code = \d+ reason = [\w.]+ message = (.*?) metadata = map\[[^\]]*\] cause = <nil>/g,
    "$1",
  );
}

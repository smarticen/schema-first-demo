import { Code, ConnectError } from "@connectrpc/connect";
import { errorI18nKey, formatContractError } from "@client/sdk";
import { contractErrorLabels as labels } from "@client/wiki/rules";

export function contractMessage(error: ConnectError) {
  const key = errorI18nKey(error);
  return key ? labels.get(key) : undefined;
}

type Area = "blueprint" | "refresh" | "source";

export function problemText(error: unknown, area: Area) {
  return formatContractError(error, labels, (err) => {
    switch (err.code) {
      case Code.Aborted:
        return area === "blueprint"
          ? "蓝图状态已改变，请先核对最新保存的内容。"
          : "资料已更新，请重新加载后再试。";
      case Code.NotFound:
        return area === "source"
          ? "这份原件已移除或暂时无法访问。"
          : "找不到对应内容，请重新加载。";
      case Code.InvalidArgument:
        return err.rawMessage || "请检查填写的内容。";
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
        return err.rawMessage || "操作未完成，请重新核对。";
    }
  });
}

// Earlier runs stored a formatted transport error in their history. Extract
// its display text only. This is never used to infer success or retry policy.
export function historicalDetail(detail: string) {
  return detail.replace(
    /error: code = \d+ reason = [\w.]+ message = (.*?) metadata = map\[[^\]]*\] cause = <nil>/g,
    "$1",
  );
}

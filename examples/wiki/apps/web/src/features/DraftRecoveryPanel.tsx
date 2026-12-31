import { useState } from "react";
import { Clipboard, RefreshCw } from "lucide-react";
import type { DraftRecovery, RecoveryAction } from "../data/collaboration";
import { message } from "../app/workspace";

type Props = { recovery: DraftRecovery; read: () => string };

export default function DraftRecoveryPanel({ recovery, read }: Props) {
  const [pending, busy] = useState(false);
  const [restore, confirm] = useState(false);
  const [manual, fallback] = useState<string>();
  const [preview, inspect] = useState<string>();
  const held = !!recovery.confirmation;
  const [status, notify] = useState("");

  async function act(action: RecoveryAction) {
    if (pending) return;
    busy(true);
    notify("");
    fallback(undefined);
    try {
      // Re-check this account's edit grant before reading any private text.
      await recovery.run(action);
      if (action === "inspect") {
        inspect(read());
        return;
      }
      if (action === "copy") {
        const text = read();
        try {
          await navigator.clipboard.writeText(text);
          notify("本地正文和评论已复制");
        } catch {
          fallback(text);
          notify("浏览器未允许自动复制，请复制下方选中的文字。");
        }
      }
    } catch (error) {
      notify(message(error));
    } finally {
      busy(false);
    }
  }

  function button(
    label: React.ReactNode,
    action: RecoveryAction | (() => void),
    className = "btn btn-primary",
  ) {
    return (
      <button
        className={className}
        disabled={pending}
        onClick={typeof action === "function" ? action : () => void act(action)}
      >
        {label}
      </button>
    );
  }
  const discard = () => confirm(true);

  return (
    <section className="draft-recovery" aria-label="恢复未同步的草稿">
      <strong>{held ? "请确认以前的本地修改" : "服务器未接收这次修改"}</strong>
      {held ? (
        <p>
          无法确认本地修改与当前编辑权限属于同一次授权。下方正文来自服务器。确认前不会发送旧稿。
        </p>
      ) : (
        <p>
          本地草稿已暂停同步。请先复制文字，再重试或重新载入服务器上的草稿。
        </p>
      )}
      {held && preview !== undefined && !restore && (
        <>
          <label>
            本地合并预览
            <textarea className="input" rows={6} readOnly value={preview} />
          </label>
          <p>
            确认后会把本地编辑、删除和评论同步给协作者。其他人的新修改仍会合并。生成完整修订还需要再次保存。
          </p>
        </>
      )}
      {restore ? (
        <>
          <p role="alert">
            这会舍弃当前页尚未同步的修改，服务器上的草稿和完整修订都会保留。
          </p>
          <div>
            {button("取消", () => confirm(false), "btn btn-outline")}
            {button("确认舍弃本地修改", "restore", "btn danger-text")}
          </div>
        </>
      ) : held ? (
        <div>
          {preview === undefined
            ? button("查看合并预览", "inspect")
            : button("确认合并并同步", "retry")}
          {button("舍弃旧稿", discard, "plain-action")}
        </div>
      ) : (
        <div>
          {button(
            <>
              <Clipboard size={14} />
              复制本地文字
            </>,
            "copy",
            "btn btn-outline",
          )}
          {button(
            <>
              <RefreshCw size={14} />
              重试同步
            </>,
            "retry",
          )}
          {button("重新载入服务器草稿", discard, "plain-action")}
        </div>
      )}
      {status && <p role="status">{status}</p>}
      {manual !== undefined && (
        <textarea
          autoFocus
          readOnly
          rows={5}
          className="input"
          aria-label="待复制的本地文字"
          onFocus={(e) => e.currentTarget.select()}
          value={manual}
        />
      )}
    </section>
  );
}

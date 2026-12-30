import { capturedInput } from "./capturedInput";
import { ImageOff } from "lucide-react";
import { type KeyboardEvent, useState } from "react";
import { orderedBlocks } from "../data/blockOrder";
import { patchText } from "../data/collaboration";
import {
  captionUpdate,
  illustration,
  type IllustrationProps,
} from "../data/liveIllustration";
import "../styles/liveIllustration.css";

export { illustration };

export default function LiveIllustration(props: IllustrationProps) {
  const { text, node, writable, undo, blocks } = props;
  const original = text.toString();
  const image = illustration(original);
  if (!image) return null;
  const { alt, src } = image;
  const id = "block-" + node.get("id");
  function navigate(event: KeyboardEvent<HTMLInputElement>) {
    if (
      event.nativeEvent.isComposing ||
      event.nativeEvent.keyCode === 229 ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey ||
      event.shiftKey ||
      !["ArrowUp", "ArrowDown", "Enter"].includes(event.key)
    )
      return;
    const previous = event.key === "ArrowUp";
    const rows = orderedBlocks(blocks);
    const index = rows.indexOf(node);
    if (index < 0) return;
    const target = rows[index + (previous ? -1 : 1)];
    if (!target) return;
    const box = document.getElementById("block-" + target.get("id"));
    if (!box) return;
    event.preventDefault();
    box.focus();
    if (box instanceof HTMLTextAreaElement || box instanceof HTMLInputElement) {
      const point = previous ? box.value.length : 0;
      box.setSelectionRange(point, point);
    }
  }
  return (
    <IllustrationFrame {...{ src, alt, id }}>
      <input
        id={id}
        type="text"
        value={alt}
        readOnly={!writable}
        aria-label="图片替代文字"
        placeholder={writable ? "添加图片描述" : undefined}
        onFocus={() => undo.stopCapturing()}
        onBlur={() => undo.stopCapturing()}
        onKeyDown={navigate}
        {...capturedInput<HTMLInputElement>((event) => {
          const value = captionUpdate(
            props,
            original,
            event.currentTarget.value,
          );
          if (value !== undefined) patchText(blocks.doc!, text, value);
        })}
      />
    </IllustrationFrame>
  );
}

export function IllustrationFrame({
  src,
  alt,
  id,
  children,
}: {
  src?: string;
  alt: string;
  id: string;
  children: React.ReactNode;
}) {
  const [failed, setFailed] = useState<string>();
  return (
    <figure className="live-illustration">
      <label htmlFor={id}>
        {src && failed !== src ? (
          <img
            src={src}
            alt={alt}
            draggable={false}
            onError={() => setFailed(src)}
          />
        ) : (
          <span className="missing-illustration">
            <ImageOff aria-hidden="true" size={18} />
            {src ? "图片加载失败" : "此图片未获准加载"}
          </span>
        )}
      </label>
      <figcaption>{children}</figcaption>
    </figure>
  );
}

import { focusRow } from "./LiveText";
import { capturedInput, composingKey } from "./capturedInput";
import { ImageOff } from "lucide-react";
import {
  type ComponentProps,
  type KeyboardEvent,
  useId,
  useState,
} from "react";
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

  function navigate(event: KeyboardEvent<HTMLInputElement>) {
    if (
      composingKey(event.nativeEvent) ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey ||
      event.shiftKey ||
      !["ArrowUp", "ArrowDown", "Enter"].includes(event.key)
    )
      return;
    const previous = event.key === "ArrowUp";
    const rows = orderedBlocks(blocks),
      index = rows.indexOf(node);
    if (index >= 0 && focusRow(rows[index + (previous ? -1 : 1)], previous))
      event.preventDefault();
  }
  return (
    <IllustrationFrame
      {...image}
      id={"block-" + node.get("id")}
      readOnly={!writable}
      onFocus={() => undo.stopCapturing()}
      onBlur={() => undo.stopCapturing()}
      onKeyDown={navigate}
      {...capturedInput<HTMLInputElement>((event) => {
        const value = captionUpdate(props, original, event.currentTarget.value);
        if (value !== undefined) patchText(blocks.doc!, text, value);
      })}
    />
  );
}

export function IllustrationFrame({
  src,
  alt,
  id,
  ...input
}: ComponentProps<"input"> & { alt: string }) {
  const localId = useId();
  const target = id ?? localId;
  const [failed, setFailed] = useState<string>();
  return (
    <figure className="live-illustration">
      <label htmlFor={target}>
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
      <figcaption>
        <input
          type="text"
          id={target}
          value={alt}
          aria-label="图片替代文字"
          placeholder={input.readOnly ? undefined : "添加图片描述"}
          {...input}
        />
      </figcaption>
    </figure>
  );
}

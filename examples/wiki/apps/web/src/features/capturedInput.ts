import {
  useLayoutEffect,
  useRef,
  type RefObject,
  type SyntheticEvent,
} from "react";
import type { Text } from "yjs";
import { trackSelection } from "../data/blockEditing";

export function composingKey(event: KeyboardEvent) {
  return event.isComposing || event.keyCode === 229;
}

// The browser has already changed the control at this point. An unrelated
// render (for example, peer presence) can restore its old controlled value
// before React's bubbling onChange reads it. Apply each native input during
// capture. Keep the change-only fallback without replaying the same input.
export function capturedInput<
  T extends HTMLTextAreaElement | HTMLInputElement = HTMLTextAreaElement,
>(update: (event: SyntheticEvent<T>) => void) {
  return {
    onInputCapture: update,
    onChange(event: SyntheticEvent<T>) {
      if (event.nativeEvent.type !== "input") update(event);
    },
  };
}

// Subscribe only while focused. Cell offsets belong to the whole Y.Text row,
// so read the latest DOM offset both before the transaction and before paint.
export function useTextSelection(
  text: Text,
  composing: RefObject<unknown>,
  mounted = true,
) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const tracker = useRef<ReturnType<typeof trackSelection> | null>(null);
  function stop() {
    tracker.current?.destroy();
    tracker.current = null;
  }
  function start() {
    const box = ref.current;
    if (!box) return;
    stop();
    tracker.current = trackSelection(text, () => {
      if (composing.current) return;
      const offset = Number(box.dataset.cellStart ?? 0);
      return {
        start: offset + box.selectionStart,
        end: offset + box.selectionEnd,
        direction: box.selectionDirection,
      };
    });
  }
  useLayoutEffect(() => {
    if (mounted && ref.current === document.activeElement) start();
    return stop;
  }, [text, composing, mounted]);
  useLayoutEffect(() => {
    const box = ref.current;
    const range = tracker.current?.consume();
    if (!box || !range || box !== document.activeElement || composing.current)
      return;
    const offset = Number(box.dataset.cellStart ?? 0);
    box.setSelectionRange(
      Math.max(0, range.start - offset),
      Math.max(0, range.end - offset),
      range.direction,
    );
  });
  return { ref, onFocusCapture: start, onBlurCapture: stop };
}

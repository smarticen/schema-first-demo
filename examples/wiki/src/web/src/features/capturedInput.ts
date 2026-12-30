import type { SyntheticEvent } from "react";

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

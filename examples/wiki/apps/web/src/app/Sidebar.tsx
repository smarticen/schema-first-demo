import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type PointerEvent,
} from "react";
import "../styles/sidebar.css";

export const phoneSidebar = "(max-width: 820px)";
function read(key: string) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}
function remember(key: string, value?: string) {
  try {
    if (value) localStorage.setItem(key, value);
    else localStorage.removeItem(key);
  } catch {
    // The controls still work for this tab if browser storage is disabled.
  }
}

export function useSidebar() {
  const panel = useRef<HTMLElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  const [mobile, menu] = useState(false);
  const [tiny, collapse] = useState(() => read("wikiSidebar") === "closed");
  const [peek, reveal] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const timer = useRef<number | undefined>(undefined);
  const focus = useRef<"panel" | "opener" | null>(null);
  const stay = useCallback(() => window.clearTimeout(timer.current), []);
  const dismiss = useCallback(() => {
    stay();
    menu(false);
    reveal(false);
  }, [stay]);
  useEffect(() => {
    const phone = window.matchMedia(phoneSidebar);
    phone.addEventListener("change", dismiss);
    return () => {
      phone.removeEventListener("change", dismiss);
      stay();
    };
  }, [dismiss, stay]);

  useEffect(() => {
    if (!mobile) return;
    const opener = menuButton.current;
    focusPanel();
    return () => {
      if (window.matchMedia(phoneSidebar).matches)
        opener?.focus({ preventScroll: true });
    };
  }, [mobile]);
  function pin(pinned: boolean) {
    const current = document.activeElement;
    if (pinned && current === opener.current) focus.current = "panel";
    if (!pinned && panel.current?.contains(current)) focus.current = "opener";
    dismiss();
    collapse(!pinned);
    remember("wikiSidebar", pinned ? "open" : "closed");
  }
  function show(keyboard = false) {
    stay();
    if (keyboard) focus.current = "panel";
    reveal(true);
    if (keyboard && peek) focusPanel();
  }
  function focusPanel() {
    const active = panel.current?.querySelector<HTMLElement>(
      'a[aria-current="location"], a[aria-current="page"]',
    );
    (active ?? panel.current)?.focus({ preventScroll: true });
    focus.current = null;
  }
  useLayoutEffect(() => {
    if (focus.current === "panel") focusPanel();
    if (focus.current === "opener") {
      opener.current?.focus({ preventScroll: true });
      focus.current = null;
    }
  }, [tiny, peek]);
  function leave() {
    if (!tiny || mobile) return;
    stay();
    timer.current = window.setTimeout(() => {
      // Radix menus are portalled outside the panel. Their triggers remain
      // expanded even while neither the panel nor the opener is hovered.
      const nav = panel.current;
      if (
        nav?.matches(":hover") ||
        opener.current?.matches(":hover") ||
        nav?.querySelector(
          ':focus-visible, [aria-haspopup][aria-expanded="true"]',
        )
      )
        return;
      dismiss();
    }, 280);
  }
  function escape() {
    if (mobile) return dismiss();
    if (
      !peek ||
      panel.current?.querySelector('[aria-haspopup][aria-expanded="true"]')
    )
      return;
    if (panel.current?.contains(document.activeElement))
      opener.current?.focus({ preventScroll: true });
    dismiss();
  }
  return {
    panel,
    mobile,
    menuButton,
    menu,
    tiny,
    peek,
    opener,
    pin,
    show,
    stay,
    leave,
    dismiss,
    escape,
  };
}

const minimum = 204;
const maximum = () =>
  Math.max(minimum, Math.min(420, Math.round(window.innerWidth / 3)));
const clamp = (n: number) =>
  Math.max(minimum, Math.min(Math.round(n), maximum()));
const widthKey = "wikiSidebarWidth";

type Drag = { pointer: number; start: number; width: number; before: string };
export function SidebarResize() {
  const grip = useRef<HTMLDivElement>(null);
  const drag = useRef<Drag | null>(null);
  const [range, measure] = useState({ width: minimum, max: maximum() });
  function apply(width: string) {
    const nav = grip.current?.parentElement;
    if (!nav) return;
    nav.toggleAttribute("data-resized", !!width);
    nav.style.setProperty("--sidebar-chosen-width", width ? width + "px" : "");
  }
  function choose(width?: number) {
    const value = width === undefined ? "" : String(clamp(width));
    apply(value);
    remember(widthKey, value);
  }
  function cancel() {
    if (!drag.current) return;
    apply(drag.current.before);
    drag.current = null;
  }
  function resize({ type, pointerId, clientX }: PointerEvent) {
    const d = drag.current;
    if (!d || d.pointer !== pointerId) return;
    const delta = clientX - d.start;
    if (type === "pointermove") return apply(String(clamp(d.width + delta)));
    if (!delta) return cancel();
    choose(d.width + delta);
    drag.current = null;
  }
  useLayoutEffect(() => {
    const nav = grip.current!.parentElement!;
    const saved = Number(read(widthKey));
    if (Number.isFinite(saved) && saved >= minimum)
      apply(String(Math.min(420, Math.round(saved))));
    function update() {
      if (window.matchMedia(phoneSidebar).matches) {
        cancel();
        return;
      }
      const width = Math.round(nav.getBoundingClientRect().width);
      if (width) measure({ width, max: maximum() });
    }
    update();
    const observer = new ResizeObserver(update);
    observer.observe(nav);
    window.addEventListener("resize", update);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", update);
    };
  }, []);
  return (
    <div
      ref={grip}
      className="sidebar-resize"
      role="separator"
      aria-label="侧栏宽度"
      aria-orientation="vertical"
      aria-controls="workspace-sidebar"
      aria-valuemin={minimum}
      aria-valuemax={range.max}
      aria-valuenow={range.width}
      aria-valuetext={range.width + " 像素"}
      tabIndex={0}
      title="拖动或按左右键调整宽度，双击或按 Enter 还原"
      onKeyDown={(event) => {
        const { key, nativeEvent, altKey, metaKey, ctrlKey } = event;
        if (nativeEvent.isComposing || altKey || metaKey || ctrlKey) return;
        if (drag.current) {
          if (key === "Escape") {
            event.preventDefault();
            cancel();
          }
          return;
        }
        const step = event.shiftKey ? 40 : 12;
        const current =
          event.currentTarget.parentElement!.getBoundingClientRect().width;
        const targets: Record<string, number | undefined> = {
          ArrowLeft: current - step,
          ArrowRight: current + step,
          Home: minimum,
          End: maximum(),
          Enter: undefined,
        };
        if (!Object.hasOwn(targets, key)) return;
        event.preventDefault();
        choose(targets[key]);
      }}
      onDoubleClick={() => choose()}
      onPointerDown={(event) => {
        if (!event.isPrimary || event.button !== 0 || drag.current) return;
        const nav = event.currentTarget.parentElement!;
        event.currentTarget.focus({ preventScroll: true });
        event.currentTarget.setPointerCapture(event.pointerId);
        drag.current = {
          pointer: event.pointerId,
          start: event.clientX,
          width: nav.getBoundingClientRect().width,
          before: nav.style
            .getPropertyValue("--sidebar-chosen-width")
            .replace("px", ""),
        };
      }}
      onPointerMove={resize}
      onPointerUp={resize}
      onPointerCancel={cancel}
      onLostPointerCapture={cancel}
    />
  );
}

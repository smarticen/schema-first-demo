import {
  createContext,
  useContext,
  useEffect,
  useEffectEvent,
  useId,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { ui } from "@client/pages/actions";
import { Link2 } from "lucide-react";
import type { ExtraProps } from "react-markdown";
import { pageLink } from "@client/pages/App";
import type { WikiPage } from "@client/wiki/v1/wiki_pb";
import "../styles/reader-sections.css";

type SectionContext = {
  page: WikiPage;
  notify: (text: string) => void;
};

const Sections = createContext<SectionContext | null>(null);

// Published entries have opaque, stable identifiers. An insertion can move the
// old first entry within its block. Only resolve it inside the same block.
function resolveSection(search: string, page: WikiPage) {
  const markers = new URLSearchParams(search).getAll("section");
  if (!markers.length) return;
  if (markers.length !== 1 || !markers[0]) return "";
  const marker = markers[0];
  if (marker.startsWith("m.")) return marker;
  const anchor = page.entries.find((entry) => entry.id === marker);
  return anchor?.blockKey
    ? page.entries.find((entry) => entry.blockKey === anchor.blockKey)?.id || ""
    : "";
}

export function ReaderSections({
  page,
  notify,
  children,
}: SectionContext & { children: ReactNode }) {
  const body = useRef<HTMLDivElement>(null);
  // The generated hash route permits only scope. Consume the outer locator
  // once so later hash navigation cannot apply it to another page.
  const [target] = useState(() => resolveSection(location.search, page));
  const expired = useEffectEvent(() =>
    notify("此章节已更改或移除，请查看当前页面。"),
  );
  useEffect(() => {
    if (target === undefined) return;
    const url = new URL(location.href);
    if (url.searchParams.has("section")) {
      url.searchParams.delete("section");
      history.replaceState(history.state, "", url.href);
    }
    let timer: number | undefined;
    let heading: HTMLElement | undefined;
    // The workspace resets scrolling after page changes. Position the section
    // only after that reset, and cancel pending work when navigation changes.
    const frame = requestAnimationFrame(() => {
      const selector =
        '.reader-heading[data-section="' + CSS.escape(target) + '"]';
      const matches = body.current?.querySelectorAll<HTMLElement>(selector);
      if (matches?.length !== 1) return expired();
      heading = matches[0]!;
      heading.focus({ preventScroll: true });
      heading.scrollIntoView({ block: "start" });
      heading.classList.add("section-target");
      timer = window.setTimeout(
        () => heading?.classList.remove("section-target"),
        2400,
      );
    });
    return () => {
      cancelAnimationFrame(frame);
      window.clearTimeout(timer);
      heading?.classList.remove("section-target");
    };
  }, [target]);
  return (
    <Sections.Provider value={{ page, notify }}>
      <div className="reader-body" ref={body}>
        {children}
      </div>
    </Sections.Provider>
  );
}

const headingTags = ["h1", "h2", "h3", "h4", "h5", "h6"] as const;
type Heading = ExtraProps & { children?: ReactNode };
export function SectionHeading({
  entryId,
  node,
  children,
}: Heading & { entryId: string }) {
  const Tag = (node?.tagName ?? "h2") as (typeof headingTags)[number];
  const context = useContext(Sections);
  const id = useId();
  const button = useRef<HTMLButtonElement>(null);
  const [manual, show] = useState("");
  if (!context || !/^[a-f0-9]{20}$/.test(entryId)) return <Tag>{children}</Tag>;
  const { page, notify } = context;
  // Markdown headings do not have their own stable identifiers. A position
  // is meaningful only within its original entry and published revision.
  const marker = node
    ? ["m", entryId, page.version, node.position?.start.offset ?? -1].join(".")
    : entryId;
  async function copy() {
    const url = new URL(import.meta.env.BASE_URL, location.origin);
    url.searchParams.set("section", marker);
    url.hash = pageLink("WikiPage", page.pageKey, page.spaceId);
    try {
      await navigator.clipboard.writeText(url.href);
      notify("章节链接已复制");
    } catch {
      show(url.href);
    }
  }
  return (
    <Tag
      className="reader-heading"
      data-section={marker}
      tabIndex={-1}
      aria-labelledby={id}
    >
      <span id={id}>{children}</span>
      {ui.icon(<Link2 size={16} />, copy, {
        ref: button,
        className: "icon-btn section-copy",
        title: "复制章节链接",
        "aria-label": "复制章节链接",
      })}
      {manual && (
        <input
          className="input section-manual"
          value={manual}
          readOnly
          autoFocus
          aria-label="请手动复制章节链接"
          onFocus={(e) => e.currentTarget.select()}
          onBlur={() => show("")}
          onKeyDown={(e) => {
            if (e.key === "Escape") button.current?.focus();
          }}
        />
      )}
    </Tag>
  );
}

export function markdownHeadings(entryId: string) {
  const heading = ({ node, children }: Heading) => (
    <SectionHeading {...{ entryId, node }}>{children}</SectionHeading>
  );
  return Object.fromEntries(headingTags.map((tag) => [tag, heading]));
}

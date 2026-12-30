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
import { Link2 } from "lucide-react";
import type { ExtraProps } from "react-markdown";
import { pageLink } from "@gen/pages/App";
import type { WikiPage } from "@gen/wiki/v1/wiki_pb";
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
      const matches = Array.from(
        body.current?.querySelectorAll<HTMLElement>(
          ".reader-heading[data-section]",
        ) ?? [],
      ).filter((node) => node.dataset.section === target);
      heading = matches.length === 1 ? matches[0] : undefined;
      if (!heading) return expired();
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

type HeadingTag = "h1" | "h2" | "h3" | "h4" | "h5" | "h6";

export function SectionHeading({
  entryId,
  tag: Tag = "h2",
  offset,
  children,
}: {
  entryId: string;
  tag?: HeadingTag;
  offset?: number;
  children: ReactNode;
}) {
  const context = useContext(Sections);
  const id = useId();
  const button = useRef<HTMLButtonElement>(null);
  const [manual, show] = useState("");
  if (!context || !/^[a-f0-9]{20}$/.test(entryId)) return <Tag>{children}</Tag>;
  const { page, notify } = context;
  // Markdown headings do not have their own stable identifiers. A position
  // is meaningful only within its original entry and published revision.
  const marker =
    offset === undefined
      ? entryId
      : ["m", entryId, page.version, offset].join(".");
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
      <button
        type="button"
        ref={button}
        className="icon-btn section-copy"
        title="复制章节链接"
        aria-label="复制章节链接"
        onClick={copy}
      >
        <Link2 size={16} />
      </button>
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
  const heading = ({
    node,
    children,
  }: ExtraProps & { children?: ReactNode }) => (
    <SectionHeading
      tag={node?.tagName as HeadingTag}
      entryId={entryId}
      offset={node?.position?.start.offset ?? -1}
    >
      {children}
    </SectionHeading>
  );
  return {
    h1: heading,
    h2: heading,
    h3: heading,
    h4: heading,
    h5: heading,
    h6: heading,
  };
}

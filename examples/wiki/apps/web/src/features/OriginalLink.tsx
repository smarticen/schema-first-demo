import { SquarePen } from "lucide-react";
import { Link } from "react-router";
import { pageLink } from "@client/pages/App";
import { can } from "@client/sdk";
import {
  saveCompleteDocument,
  syncDocument,
} from "@client/wiki/v1/wiki-WikiService_connectquery";
import type { LibraryItem } from "@client/wiki/v1/wiki_pb";
import type { SearchKnowledgeResponse } from "@client/retrieval/v1/retrieval_pb";
import type { WorkspaceInfo } from "../app/workspace";

// Match the editor's space role, never a similarly named account role.
// The library inventory joins the current complete revision in this space.
// A historical citation still opens its snapshot but cannot select a draft.
export function editableOriginals(
  info: Pick<
    WorkspaceInfo,
    "principal" | "role" | "id" | "can" | "libraryDocs"
  >,
) {
  const docs = new Map<string, LibraryItem>();
  const { id, scopes } = info.principal;
  const member = { id, scopes, roles: [info.role] };
  if (can(syncDocument, member, info.id) && info.can(saveCompleteDocument)) {
    for (const doc of info.libraryDocs) {
      if (doc.kind === "doc" && doc.id && doc.version)
        docs.set(doc.id + "@" + doc.version, doc);
    }
  }
  return docs;
}

// A set of anchors in a single revision identifies one editable original.
// Do not guess from a title, a URL or the first member of a joint proof.
export function originalFor(
  docs: ReadonlyMap<string, LibraryItem>,
  refs: readonly string[],
  resolved?: SearchKnowledgeResponse["resolvedSources"],
) {
  if (!docs.size || !refs.length) return;
  const key = refs[0]!.split("#", 1)[0]!;
  const doc = docs.get(key);
  if (!doc) return;
  const source = resolved?.[key];
  if (
    resolved &&
    (source?.sourceType !== "library" ||
      source.sourceId !== doc.id ||
      source.version !== doc.version)
  )
    return;
  const prefix = key + "#";
  for (const ref of refs) {
    if (!ref.startsWith(prefix) || ref.length === prefix.length) return;
    if (source && !source.anchors.includes(ref.slice(prefix.length))) return;
  }
  return doc;
}

// Create a fresh picker for each visible result list. A revision gets one
// shortcut at the first unambiguous citation, in display order.
export function originalPicker(
  info: Parameters<typeof editableOriginals>[0],
  resolved?: SearchKnowledgeResponse["resolvedSources"],
) {
  const remaining = editableOriginals(info);
  return (refs: readonly string[]) => {
    const doc = originalFor(remaining, refs, resolved);
    if (doc) remaining.delete(doc.id + "@" + doc.version);
    return doc;
  };
}

export function OriginalLink({
  doc,
  spaceId,
}: {
  doc?: LibraryItem;
  spaceId: string;
}) {
  if (!doc) return null;
  return (
    <Link
      className="edit-original"
      to={pageLink("library", doc.id, spaceId)}
      title={"在文档库编辑「" + doc.title + "」"}
      aria-label={"编辑原稿「" + doc.title + "」"}
    >
      <SquarePen size={14} aria-hidden="true" /> 编辑原稿
    </Link>
  );
}

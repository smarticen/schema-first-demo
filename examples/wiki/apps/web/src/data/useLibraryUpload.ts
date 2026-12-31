import { useState } from "react";
import { useMutation } from "@connectrpc/connect-query";
import { uploadDocument } from "@client/wiki/v1/wiki-WikiService_connectquery";
import type { LibraryItem } from "@client/wiki/v1/wiki_pb";
import { message, type WorkspaceProps } from "../app/workspace";
import { useViewDelivery } from "../app/useViewDelivery";

export const formats =
  ".txt,.md,.markdown,.html,.htm,.csv,.tsv,.xlsx,.pdf,.ppt,.pptx,.doc,.docx,.jpg,.jpeg,.png,.gif,.webp";

export function useLibraryUpload({
  space,
  refresh,
  notify,
  go,
}: WorkspaceProps) {
  const visit = useViewDelivery();
  const [busy, wait] = useState(false);
  const upload = useMutation(uploadDocument, { gcTime: 0 });
  async function send(
    file: File | undefined,
    folder: string,
    item?: LibraryItem,
  ) {
    if (busy || !file) return;
    if (file.size > 12 * 1024 * 1024 || file.size === 0) {
      notify("文件应非空且不超过 12 MB");
      return;
    }
    if (item && !confirm("上传新文件将替换此原件的当前内容，确认继续？"))
      return;
    wait(true);
    try {
      const content = new Uint8Array(await file.arrayBuffer());
      if (!visit.current()) return;
      const { id } = await upload.mutateAsync({
        spaceId: space.id,
        parent: folder,
        filename: file.name,
        content,
        replaceId: item?.id,
        baseVersion: item?.version,
      });
      if (!visit.current()) return;
      refresh();
      go("library", id);
    } catch (e) {
      if (visit.current()) notify(message(e));
    } finally {
      wait(false);
    }
  }
  return { busy, send };
}

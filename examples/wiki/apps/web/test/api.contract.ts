import { callUnaryMethod } from "@connectrpc/connect-query";
import type { WikiPageFormProps } from "@client/pages/WikiPage";
import { updateWikiPageInput } from "@client/pages/WikiPage";
import {
  createWikiPage,
  saveLibraryItem,
} from "@client/wiki/v1/wiki-WikiService_connectquery";
// Compile-only checks for the application and generated client contracts.
import { createBrowserClients } from "@client/sdk";
import { transport, api, stamp } from "../src/data/api";
import { initial } from "../src/data/collaboration";

export async function checkContracts() {
  const item = await callUnaryMethod(transport, createWikiPage, {
    wikiPage: {
      spaceId: "s",
      version: 9007199254740993n,
      sourceRefs: ["a"],
    },
  });
  stamp(item.updatedAt);
  await callUnaryMethod(transport, saveLibraryItem, {
    spaceId: "s",
    item: { title: "test" },
    initial: initial("test"),
  });

  await callUnaryMethod(transport, createWikiPage, {
    // @ts-expect-error protobuf int64 must stay exact
    wikiPage: { version: 9007199254740993 },
  });
  // @ts-expect-error derived summary is never writable
  updateWikiPageInput(item, { summary: "x" });
  // @ts-expect-error immutable keys are only accepted on create
  updateWikiPageInput(item, { pageKey: "x" });
  // @ts-expect-error scoped editor requires a workspace
  const unscoped: WikiPageFormProps = {};
  // @ts-expect-error title is not a resource reference
  const choices: WikiPageFormProps["choices"] = { title: [] };
  void [unscoped, choices];
  // @ts-expect-error the domain model uses generated field names
  await api.saveBlueprint({ schema_key: "x" }, () => {});
  // @ts-expect-error bytes cannot be sent as pre-encoded text
  await callUnaryMethod(transport, saveLibraryItem, { initial: "AA==" });
  // @ts-expect-error response field names come from the same descriptor
  item.source_refs;
  // @ts-expect-error timestamps are not strings or JS dates
  stamp(new Date());
  const client = createBrowserClients({ baseUrl: "/rpc" })[
    "wiki.v1.WikiService"
  ];
  // @ts-expect-error standard Yjs binary frames are not RPC request fields
  await client.documentStatus({ payload: "ignored" });
  // @ts-expect-error updates take a FieldMask, never the HTTP query string
  await client.updateWikiPage({ wikiPage: item, updateMask: "title" });
}

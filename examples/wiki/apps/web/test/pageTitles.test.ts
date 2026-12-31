import test from "node:test";
import assert from "node:assert/strict";
import { inKeyOrder, keyBatches } from "../src/data/pageTitles";
import { create } from "@bufbuild/protobuf";
import { createRouterTransport, Code, ConnectError } from "@connectrpc/connect";
import { TransportProvider } from "@connectrpc/connect-query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { PageListingSchema } from "@client/wiki/v1/wiki_pb";
import { browseDirectory } from "@client/wiki/v1/wiki-WikiService_connectquery";
import { RelatedOwner } from "../src/features/RelatedOwner";
import { mediaEvidence } from "../src/data/mediaEvidence";

test("Favorite titles come only from current results, even beyond the recent window", () => {
  const keys = Array.from({ length: 205 }, (_, i) => "sky/" + i);
  const batches = keyBatches(["", ...keys, ...keys]);
  assert.deepEqual(
    batches.map((rows) => rows.length),
    [100, 100, 5],
  );
  assert.deepEqual(batches.flat(), [...keys].sort());
  const visible = new Map([
    ["sky/204", { title: "可见 B" }],
    ["sky/77", { title: "可见 A" }],
  ]);
  assert.deepEqual(
    inKeyOrder(["sky/77", "gone", "sky/77", "sky/204"], visible),
    [{ title: "可见 A" }, { title: "可见 B" }],
  );
  assert.deepEqual(keyBatches([]), []);
});

test("A media mount must match the exact revision and paragraph evidence", () => {
  const evidence = ["guide@7#p4", "guide@8#p3", "screen@7#p2"];
  assert.equal(mediaEvidence("guide~img1@7#p4", evidence), "guide@7#p4");
  assert.equal(mediaEvidence("screen@7#p2", evidence), "screen@7#p2");
  assert.equal(mediaEvidence("guide~img1@8#p4", evidence), undefined);
  assert.equal(mediaEvidence("guide~img1@7#p3", evidence), undefined);
  assert.equal(mediaEvidence("guide~img1@7", evidence), undefined);
  assert.equal(mediaEvidence("other@7#p4", evidence), undefined);
  assert.equal(mediaEvidence("guide~img1@#p4", ["guide@#p4"]), undefined);
});

test("related owners batch the visible keys and hide stale labels after denial", async () => {
  const client = new QueryClient();
  const choices = Array.from({ length: 10 }, (_, i) => "card/" + i);
  const page = (pageKey: string) =>
    create(PageListingSchema, {
      pageKey,
      title: "Title " + pageKey,
      topicId: pageKey,
      schemaId: "card",
    });
  let denied = false;
  const transport = createRouterTransport((router) => {
    router.rpc(browseDirectory, ({ spaceId, pageKeys }) => {
      assert.equal(spaceId, "space");
      assert.deepEqual(pageKeys, [...choices.slice(1, 8), "card/9"]);
      if (denied) throw new ConnectError("revoked", Code.PermissionDenied);
      return {
        items: [
          page("card/9"),
          page("card/2"),
          page("card/8"),
          { ...page("card/3"), archived: true },
          { ...page("card/4"), schemaId: "other" },
        ],
      };
    });
  });
  const info = { id: "space", pages: [{ ...page("card/0"), typeId: "card" }] };
  function render(retrySelected?: () => void) {
    const picker = createElement(RelatedOwner, {
      info,
      choices,
      label: "所属对象",
      selected: "card/9",
      targetType: "card",
      choose() {},
      retrySelected,
    });
    return renderToStaticMarkup(
      createElement(
        TransportProvider,
        { transport },
        createElement(QueryClientProvider, { client }, picker),
      ),
    );
  }
  assert.match(render(), /正在读取关联对象/);
  const [query, ...others] = client.getQueryCache().getAll();
  assert.ok(query);
  assert.equal(others.length, 0);
  assert.ok(!("refetchInterval" in query.options));
  await query.fetch();
  const html = render();
  assert.match(html, /Title card\/0/);
  assert.match(html, /Title card\/2/);
  assert.match(html, /Title card\/9/);
  assert.doesNotMatch(html, /Title card\/[348]/);
  assert.match(html, /重新读取关联对象/);
  assert.doesNotMatch(
    render(() => {}),
    /Title card\/9/,
  );
  denied = true;
  await assert.rejects(query.fetch(), /revoked/);
  assert.doesNotMatch(render(), /Title card\/[29]/);
  assert.match(render(), /重新读取关联对象/);
  client.clear();
});

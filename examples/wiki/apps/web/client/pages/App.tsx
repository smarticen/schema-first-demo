/** @jsxRuntime automatic */
import { createApplication, type Resource } from "./application.js";
import { idempotency, mayAccess } from "../sdk.js";
import * as rpc0 from "../source/v1/source-SourceService_connectquery.js";
import { SourcePage as Page0 } from "./Source.js";
import * as rpc1 from "../space/v1/space-SpaceService_connectquery.js";
import { SpacePage as Page1 } from "./Space.js";
import * as rpc2 from "../wiki/v1/wiki-WikiService_connectquery.js";
import { WikiPagePage as Page2 } from "./WikiPage.js";

export { pageLink, useAppNavigation, useAppRoute, type NavigationEntry } from "./application.js";
export type { PageRoute } from "./fields.js";

export type ResourceName = "Source" | "Space" | "WikiPage";
export const resources: readonly Resource<ResourceName>[] = [
  {
    name: "Source", title: "数据源", parent: "Space", scoped: true,
    methods: { list: rpc0.listSources, detail: rpc0.getSource, create: rpc0.createSource, edit: rpc0.updateSource },
    render: route => <Page0 scope={route.scope} route={route} />,
  },
  {
    name: "Space", title: "空间", parent: "", scoped: false,
    methods: { list: rpc1.listSpaces, detail: rpc1.getSpace, create: rpc1.createSpace, edit: rpc1.updateSpace },
    render: route => <Page1 route={route} />,
  },
  {
    name: "WikiPage", title: "页面", parent: "Space", scoped: true,
    methods: { list: rpc2.listWikiPages, detail: rpc2.getWikiPage, create: rpc2.createWikiPage, edit: rpc2.updateWikiPage },
    render: route => <Page2 scope={route.scope} route={route} />,
  },
];

export const { Application, mountApp } = createApplication(resources, mayAccess, [
  idempotency,
  next => request => {
    if (["localhost", "127.0.0.1", "[::1]"].includes(location.hostname)) {
      request.header.set("X-Wiki-Local", "1");
    }
    return next(request);
  },
]);

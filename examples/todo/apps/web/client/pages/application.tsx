/** @jsxRuntime automatic */
import { createContext, Suspense, useCallback, useContext, useMemo, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { createHashRouter, RouterProvider, Link, matchRoutes, useLocation, useNavigate } from "react-router";
import type { DescMethod } from "@bufbuild/protobuf";
import type { Interceptor, Transport } from "@connectrpc/connect";
import { TransportProvider, useTransport } from "@connectrpc/connect-query";
import { createConnectTransport } from "@connectrpc/connect-web";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { Principal } from "../rpc.js";
import { Identity, type PageRoute, type Mode } from "./controls.js";

export type NavigationEntry = { name: string; title: string; href: string };
type PageView = ReactNode | ((route: PageRoute) => ReactNode);

function renderView(view: PageView, page: PageRoute): ReactNode {
  return typeof view === "function" ? view(page) : view;
}

export type Resource<Name extends string> = {
  name: Name;
  title: string;
  parent: string;
  scoped: boolean;
  methods: Record<Mode, DescMethod>;
  render: (route: PageRoute) => ReactNode;
};

const patterns = [
  { path: "/", id: "list" },
  { path: "/:name", id: "list" },
  { path: "/:name/new", id: "create", caseSensitive: true },
  { path: "/:name/:id/edit", id: "edit", caseSensitive: true },
  { path: "/:name/:id", id: "detail" },
];

export function pageLink(name: string, id = "", scope = "", mode: Mode = id ? "detail" : "list") {
  const suffix = mode === "create" ? "/new" : id ? "/" + encodeURIComponent(id) + (mode === "edit" ? "/edit" : "") : "";
  return "/" + encodeURIComponent(name) + suffix + (scope ? "?" + new URLSearchParams({ scope }) : "");
}

export function useAppRoute() {
  const location = useLocation();
  const navigate = useNavigate();
  const match = matchRoutes(patterns, location)?.[0];
  const params = new URLSearchParams(location.search);
  const scope = params.get("scope") ?? "";
  const name = match?.params.name ?? "";
  const id = match?.params.id ?? "";
  const mode = match?.route.id;
  const go = useCallback((to: string, item = "", parent = scope, replace = false) => {
    void navigate(pageLink(to, item, parent), { replace });
  }, [navigate, scope]);
  return { name, id, scope, mode, go,
    valid: !!match && params.size === (scope ? 1 : 0) && !location.hash };
}

const Navigation = createContext<readonly NavigationEntry[]>([]);
export function useAppNavigation() { return useContext(Navigation); }

// Each client supplies its own routes, grant evaluator and transport hooks.
export function createApplication<Name extends string>(
  resources: readonly Resource<Name>[],
  mayAccess: (method: DescMethod, principal?: Principal | null, scope?: string) => boolean,
  interceptors: Interceptor[],
) {
  type ApplicationProps = {
    principal?: Principal | null;
    scope?: string;
    home?: Name;
    views?: Partial<Record<Name, PageView>>;
    extensions?: readonly { name: string; title: string; method: DescMethod; element: ReactNode }[];
    layout?: (props: { navigation: readonly NavigationEntry[]; content: ReactNode }) => ReactNode;
  };

  function Application({ principal, scope: bound, home, views, extensions = [], layout }: ApplicationProps) {
    const route = useAppRoute();
    const navigate = useNavigate();
    const scope = bound ?? route.scope;
    // Connect-Query includes transport identity in every query key. Rotate it
    // on grant/scope changes, including when an identity loses a role in place.
    const upstream = useTransport();
    const session = JSON.stringify([principal === undefined, principal?.id, principal?.permissions, principal?.roles, principal?.scopes, scope]);
    const transport = useMemo<Transport>(() => ({
      unary: upstream.unary.bind(upstream),
      stream: upstream.stream.bind(upstream),
    }), [upstream, session]);
    const visible = (r: Resource<Name>, parent: string) => (!r.scoped || !!parent) && mayAccess(r.methods.list, principal, parent);
    const navigation: NavigationEntry[] = [];
    for (const r of resources) {
      if (visible(r, scope)) navigation.push({ name: r.name, title: r.title, href: pageLink(r.name, "", scope) });
    }
    const names = new Set<string>(resources.map(r => r.name));
    for (const e of extensions) {
      if (!e.name || names.has(e.name)) throw new Error("Invalid or duplicate route " + e.name);
      names.add(e.name);
      if (mayAccess(e.method, principal, scope)) navigation.push({ name: e.name, title: e.title, href: pageLink(e.name, "", scope) });
    }
    const name = route.name || home || navigation[0]?.name;
    const resource = resources.find(item => item.name === name);
    const extension = extensions.find(item => item.name === name);
    const { id, mode } = route;
    const denied = <p role="alert">无访问权限</p>;
    const missing = <p role="alert">页面不存在</p>;
    let content: ReactNode = denied;
    if (!route.valid || (name && !resource && !extension)) {
      content = missing;
    } else if ((!route.scope || scope === route.scope) && navigation.some(n => n.name === name)) {
      if (resource && (mode === "list" || mode === "detail" || mode === "edit" || mode === "create")) {
        const allowed = mayAccess(resource.methods[mode], principal, scope)
          && (mode !== "edit" || mayAccess(resource.methods.detail, principal, scope));
        if (allowed) {
          const page: PageRoute = {
            scope, id, mode,
            open: (next, item = "") => void navigate(pageLink(resource.name, item, scope, next), { replace: next === "list" }),
            related: key => resources.filter(r => r.parent === resource.name && visible(r, key)).map(r =>
              <Link key={r.name} to={pageLink(r.name, "", key)}>{r.title}</Link>),
          };
          content = renderView(views?.[resource.name], page) ?? resource.render(page);
        }
      } else if (extension) {
        content = mode === "list" || mode === "detail" ? extension.element : missing;
      }
    }
    const body = <Suspense key={JSON.stringify([session, name])} fallback={<p role="status">加载中…</p>}>{content}</Suspense>;
    return <TransportProvider transport={transport}><Identity.Provider value={principal}>
      <Navigation.Provider value={navigation}>
        {layout ? layout({ navigation, content: body }) : <>
          {(navigation.length > 1 || !route.valid || !navigation.some(n => n.name === name)) &&
            <nav aria-label="导航" className="mx-auto flex max-w-4xl flex-wrap gap-2 px-6 pt-5">
              {navigation.map(item => <Link key={item.name} to={item.href}
                className="rounded-lg px-4 py-2 text-sm font-medium hover:bg-neutral-100 aria-[current=page]:bg-neutral-900 aria-[current=page]:text-white"
                aria-current={name === item.name ? "page" : undefined}>{item.title}</Link>)}
            </nav>}
          {body}
        </>}
      </Navigation.Provider>
    </Identity.Provider></TransportProvider>;
  }

  type MountOptions = ApplicationProps & {
    children?: ReactNode;
    transport?: Transport;
    client?: QueryClient;
    root?: HTMLElement | null;
  };

  function mountApp({ root = document.getElementById("root"), transport, client, children, ...props }: MountOptions = {}) {
    if (!root) throw new Error("Missing application root");
    const rpc = transport ?? createConnectTransport({
      baseUrl: "/rpc", useBinaryFormat: true,
      interceptors,
    });
    const app = createRoot(root);
    // Keep deep links and enable native navigation blocking for unsaved forms.
    const router = createHashRouter([{ path: "*", element: children ?? <Application {...props} /> }]);
    app.render(<TransportProvider transport={rpc}>
      <QueryClientProvider client={client ?? new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </TransportProvider>);
    return app;
  }

  return { Application, mountApp };
}

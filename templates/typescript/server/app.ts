import { existsSync } from "node:fs";
import { mkdir } from "node:fs/promises";
import { createServer } from "node:http";
import { createServer as createHttp2Server, type ServerHttp2Session } from "node:http2";
import { dirname } from "node:path";
import { Code, ConnectError } from "@connectrpc/connect";
import { connectNodeAdapter } from "@connectrpc/connect-node";
import sirv from "sirv";
import { registerServices } from "../src/gen/sdk.js";
import { contextValues } from "./auth.js";
import { openServices } from "./gen/registry.js";
import { createPolicy, type PolicyOptions } from "./policy.js";

interface ServerOptions extends PolicyOptions {
  database: string;
  host?: string;
  port: number;
  http2Port?: number;
}

export async function startServer(options: ServerOptions) {
  const assets = existsSync("dist/index.html") ? sirv("dist", { etag: true, maxAge: 0 }) : undefined;
  const shutdown = new AbortController();
  const host = options.host ?? "127.0.0.1";
  if (options.database && options.database !== ":memory:" && !/^[a-z]+:\/\//iu.test(options.database)) {
    await mkdir(dirname(options.database), { recursive: true });
  }
  const services = await openServices(options);
  const rpc = connectNodeAdapter({
    routes: (router) => registerServices(router, services.handlers),
    requestPathPrefix: "/rpc",
    contextValues,
    ...createPolicy(options),
    grpc: false,
    grpcWeb: false,
    requireConnectProtocolHeader: true,
    readMaxBytes: 4 << 20,
    writeMaxBytes: 4 << 20,
    shutdownSignal: shutdown.signal,
  });
  const http = createServer((req, res) => {
    if (!assets || req.url?.startsWith("/rpc/")) return rpc(req, res);
    if (req.method !== "GET" && req.method !== "HEAD") {
      res.writeHead(405, { Allow: "GET, HEAD" }).end();
      return;
    }
    res.setHeader("X-Content-Type-Options", "nosniff");
    res.setHeader(
      "Content-Security-Policy",
      "default-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'",
    );
    assets(req, res);
  });

  // Optional h2c listener for Connect clients that upload streams.
  const h2 = options.http2Port === undefined ? undefined : createHttp2Server(rpc);
  const sessions = new Set<ServerHttp2Session>();
  h2?.on("session", (session) => {
    sessions.add(session);
    session.once("close", () => sessions.delete(session));
  });

  type Listener = typeof http | NonNullable<typeof h2>;
  function listen(server: Listener, port: number) {
    return new Promise<number>((resolve, reject) => {
      server.once("error", reject);
      server.listen(port, host, () => {
        server.off("error", reject);
        const address = server.address();
        if (address && typeof address !== "string") resolve(address.port);
        else reject(new Error("expected TCP listener"));
      });
    });
  }

  async function close() {
    shutdown.abort(new ConnectError("server stopping", Code.Unavailable));
    const timer = setTimeout(() => {
      http.closeAllConnections();
      for (const session of sessions) session.destroy();
    }, 5_000).unref();
    const stop = (server: Listener) => new Promise<void>((resolve) => server.close(() => resolve()));
    const closed = [stop(http)];
    if (h2) closed.push(stop(h2));
    for (const session of sessions) session.close();
    await Promise.all(closed);
    clearTimeout(timer);
    await services.close();
  }

  try {
    const port = await listen(http, options.port);
    const http2Port = h2 && options.http2Port !== undefined ? await listen(h2, options.http2Port) : undefined;
    return { port, http2Port, cells: services.cells, close };
  } catch (error) {
    await close();
    throw error;
  }
}

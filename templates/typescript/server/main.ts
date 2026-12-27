import { startServer } from "./app.js";
import { config } from "./config.js";

const host = process.env.SF_HOST ?? "127.0.0.1";
const app = await startServer({
  host,
  port: Number(process.env.PORT ?? 8000),
  http2Port: process.env.SF_HTTP2_PORT ? Number(process.env.SF_HTTP2_PORT) : undefined,
  ...config,
});

console.info(`http://${host}:${app.port}`);
if (app.http2Port) console.info(`Connect h2c http://${host}:${app.http2Port}/rpc`);

const stop = async () => {
  process.off("SIGINT", stop);
  process.off("SIGTERM", stop);
  await app.close();
};
process.once("SIGINT", stop);
process.once("SIGTERM", stop);

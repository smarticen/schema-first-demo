export function handle(request: Request): Response {
  if (request.method === "GET" && new URL(request.url).pathname === "/healthz") {
    return new Response(null, { status: 204 });
  }
  return new Response(null, { status: 404 });
}

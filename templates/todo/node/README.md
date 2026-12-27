# TypeScript application

## Run locally

Use a built `sf` binary, Buf, Node.js 22.13+ on the 22.x line or 24+, and npm.

```sh
sf doctor
sf verify
sf dev
```

Open [the application](http://127.0.0.1:8000/). To edit the React UI with hot reload, run `npm --prefix web run dev` in another terminal. The web app calls `/rpc` on the same origin. `PORT` changes the development port and `SF_HOST` changes the bind address.

## Develop

- Change the Protobuf contracts under `proto/api/`, then run `sf generate`. Declare method and field policies in `sf.arch.v2` and validation rules in `buf.validate`.
- Edit `web/server/handlers/` for services and `web/server/cells/` for local actor, shard or pipeline handlers. New services get starter methods. Add implementations for new RPCs on existing services.
- Use the generated Connect clients and Connect Query descriptors in `web/src/`. The SDK and registry in `web/src/gen/` and `web/server/gen/` are generated.
- Use `sf verify` for generation, compilation, testing and quality checks. Keep `web/package-lock.json` synchronized with both workspace manifests.

## Deploy

After building, keep `web/.build`, `web/dist`, the workspace manifests and production dependencies together. From `web/` run `node .build/server/main.js`. Set `SF_TODO_DB` to a persistent file. Replace the sample authentication in `web/server/config.ts` and `web/server/auth.ts`, disable the local identity with `SF_DEV_LOCAL=0` and terminate TLS at your ingress. The sample `SF_TODO_TOKEN` grants Todo access only. Rate limits, idempotency, caches and queued tasks are process-local.

# TypeScript resource application

This app uses Protobuf, Connect Node, React, Vite, Tailwind CSS and TanStack Query. Use a built `sf` binary, Buf, Node.js 22.13+ on the 22.x line or 24+, and npm. SQLite is the default. PostgreSQL and MySQL projects also use Atlas and Docker for isolated migration checks.

```sh
sf doctor
sf dev
```

Open [the app](http://127.0.0.1:8000/). For hot reload, run `npm --prefix web run dev` in a second terminal. Use `PORT` and `SF_HOST` to configure the server. `SF_DATABASE` selects the local SQLite file. Keep `SF_DEV_LOCAL` disabled outside local development. Set `SF_API_TOKEN` for the sample bearer identity and replace the identity provider before deployment.

## Make changes

- Edit resource messages under `proto/model/` or handwritten services under `proto/api/`. Each public service with `sf.starter = crud` in `cell.meta` gets a page. Set `type_contract.crud.title`, `display_field` and `field_contract.meta["label"]` to customize the UI.
- Run `sf generate` after changing Protobuf sources. `web/src/gen/` and `web/server/gen/` are regenerated. Migrate existing databases separately before changing the storage shape.
- Edit the React UI under `web/src/`. Extend service handlers under `web/server/handlers/`. Use `google.api.resource_reference` for a local ID relation. Define an association message with two required references and `type_contract.crud.unique_together` for a many-to-many relationship.
- Keep the request examples in `web/test/server.resource.test.mjs` valid for your domain constraints. The SQLite tests exercise numeric limits separately.
- Before delivery, run `sf verify --strict-tools` once to generate, test, check and build the application. Keep the workspace manifests and `web/package-lock.json` in sync. Serve a production build from `web/` with `node .build/server/main.js` after providing persistent storage, TLS and authentication.

## PostgreSQL and MySQL

Generate with `--db postgres` or `--db mysql`. The server shares one native `pg` or `mysql2` pool across all resources. Set `ATLAS_DATABASE_URL` to a `postgres://` or `mysql://` development database. `sf dev` applies pending migrations before startup. For driver-specific options or separate application credentials, also set `SF_DATABASE_URL` to the same database and schema. Node uses this URL first and falls back to `ATLAS_DATABASE_URL`. Use TLS and a trusted server certificate.

Set `SF_DB_POOL_SIZE` to a positive integer to change the default limit of 16 connections. The server admits at most 256 queued and running database operations across all resources.

Review `internal/data/sql/migrations/` before deployment. Run `sf migrate apply` with migration credentials. The standalone Node server checks that the expected tables and columns can be read during startup and leaves schema changes to Atlas.

The default tests use isolated SQLite databases. To exercise the selected pool, create a **fresh disposable database** and set `SF_TEST_DATABASE_URL` to its URL. The test writes sample records. Discard the database afterwards.

```sh
sf migrate apply --url "$SF_TEST_DATABASE_URL"
npm --prefix web test
```

## SQLite migrations

New tables record their field names and Protobuf types in `__sf_resource_types`. Startup checks both this record and the physical columns. SQLite stores `int64` and `uint64` as signed integers, so reading an old `-1` as unsigned would produce `18446744073709551615`. A missing or mismatched record blocks startup.

When upgrading an older starter, merge `web/server/schema.ts` and the initialization changes in `web/server/resource-store.ts` from a freshly generated TypeScript resource project. `sf generate` preserves application-owned server files.

1. Stop all writers and back up the database. Compare the previous deployed `.proto` with the proposed one. For a legacy database without metadata, recover the original field types before proceeding.
2. Run `sf generate` and then `node web/.build/server/schema.js` from the project root. The command prints the catalog DDL and the expected `INSERT` for review. It opens no database.
3. In your migration tool, use a single transaction for any column changes, data conversion, and the printed SQL. For an existing metadata row, remove only the matching row using both `table_name` and the reviewed old `field_types` in the `WHERE` clause. Require exactly one match. Skip removal on a legacy database. The printed `INSERT` refuses to overwrite a conflicting record.
4. Verify representative values on a migrated copy before applying the migration and restarting the service. A signature change alone cannot convert data.

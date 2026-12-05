# Production cutover checklist

The production Compose file is intentionally separate from the local development stack. It has no Postgres service or database volume, requires production-prefixed host variables for the existing database, JWT secret, and uploads path, and publishes Caddy only on `127.0.0.1:8080`. It maps the database and JWT values to the container's required `DB_DSN` and `JWT_SECRET`. The distinct host variable names prevent the repository's local `.env` settings from silently satisfying production configuration.

## Go/no-go gates

- [ ] Confirm the production checkout and both Apache vhosts are still in their expected state. Do not stop or remove the old app container.
- [ ] Identify the existing database endpoint that the new API container can reach. Provide the deployment operator only a sanitized DSN shape such as `postgres://<redacted>@<host>:<port>/<database>?sslmode=<mode>`; do not copy credentials into this repository, command output, or chat.
- [ ] Identify the existing host directory containing uploaded files. Set `UPLOADS_DIR` to that existing absolute path; the bind mounts refuse to create a missing host directory and are read-only.
- [ ] Take and verify a restorable backup of the existing database before any traffic change. Use the approved secret store/libpq service configuration for credentials and store the backup outside the checkout with restricted access.
- [ ] Compare the live database schema against the API's actual queries and migrations using read-only catalog queries. Do not run `migrate up`, apply DDL, or otherwise modify production data as part of this cutover.
- [ ] Proceed only if every required relation, column, type, and constraint is compatible. The checked-in dump is only a historical snapshot, not evidence of the current production schema.
- [ ] Supply `JWT_SECRET` from the production secret store. It must contain at least 32 bytes; the API refuses a shorter value when `APP_ENV=production`.

### Read-only schema report to collect

Run these queries against the production database using a read-only account, and return only their results. They contain metadata, not row data:

```sql
SELECT current_setting('server_version') AS server_version,
       current_database() AS database_name;

SELECT table_name, column_name, data_type, udt_name, is_nullable, column_default
FROM information_schema.columns
WHERE table_schema = 'public'
  AND table_name IN (
    'users', 'categories', 'menu_items', 'orders', 'order_items',
    'recommendations', 'analytics_events', 'ratings', 'schema_migrations'
  )
ORDER BY table_name, ordinal_position;

SELECT table_name, constraint_name, constraint_type
FROM information_schema.table_constraints
WHERE table_schema = 'public'
  AND table_name IN (
    'users', 'categories', 'menu_items', 'orders', 'order_items',
    'recommendations', 'analytics_events', 'ratings', 'schema_migrations'
  )
ORDER BY table_name, constraint_type, constraint_name;

SELECT version, dirty FROM public.schema_migrations;
```

If `schema_migrations` does not exist, report that rather than substituting another query. Also report the sanitized database host/port/database/SSL mode, whether it is a host service or another container, and (if containerized) the Docker network the new API can use. Do not provide a username, password, full DSN, environment dump, or any table contents.

The repository's checked-in baseline and saved SQL snapshot both omit `users.reset_token_hash`, `users.reset_token_expiry`, and `menu_items.popular`, although current API code references them. The saved SQL snapshot also has no `ratings` table, while migration 000008 and the ratings endpoints require it. These are cutover blockers unless read-only inspection confirms production already has compatible schema objects; do not resolve them by applying migrations during this deployment.

## Stage and verify beside the old app

1. Make the protected production environment available to Docker Compose without putting it in the repository. It must define `BLESSEDBITES_PROD_DB_DSN`, `BLESSEDBITES_PROD_JWT_SECRET`, and `BLESSEDBITES_PROD_UPLOADS_DIR`. Do not print or commit those values.
2. From the production checkout, build and start only the new project under a distinct Compose project name. This leaves the current app on port 4000 untouched and creates no Postgres volume:

   ```sh
   docker compose --env-file /secure/path/production.env \
     -p blessedbites-svelte \
     -f docker-compose.production.yml up -d --build
   ```

3. Check Compose service status and logs without printing environment values. Confirm the API started and connected to the existing database.
4. Verify these read-only requests on the host. Do not test order creation, admin writes, signup, or other mutating endpoints before cutover:

   ```sh
   curl -fsS -o /dev/null -w 'frontend HTTP %{http_code}\n' http://127.0.0.1:8080/
   curl -fsS http://127.0.0.1:8080/api/v1/health
   curl -fsS -o /dev/null -w 'menu HTTP %{http_code}\n' http://127.0.0.1:8080/api/v1/menu
   curl -fsS -o /dev/null -w 'categories HTTP %{http_code}\n' http://127.0.0.1:8080/api/v1/categories
   ```

   Confirm the frontend response is the Svelte site, health returns HTTP 200, and menu/categories return HTTP 200 (not 404/500). Verify representative uploaded images load from `/uploads/...`.
5. Reconfirm the database backup is readable/restorable, schema gate is approved, and both vhosts are ready to be updated. Do not proceed if any check fails.

## Cut over (not performed by this repository change)

Only after all gates and staging checks pass, update **both** Apache vhosts for `blessedbites.bz` to proxy `/` to `http://127.0.0.1:8080/`, then perform the approved graceful Apache reload. Keep the old port-4000 container and all existing database/upload storage intact during the observation period. Verify the public Svelte site and `/api/v1/health`, `/api/v1/menu`, and `/api/v1/categories` after the traffic switch.

## Roll back

If public checks fail, restore **both** Apache vhosts to `http://127.0.0.1:4000/` and gracefully reload Apache. Verify the old public site is back, leave the old containers and all data untouched, and investigate the new stack separately. After traffic is confirmed back on port 4000, the new project may be stopped without removing its data directories:

```sh
docker compose --env-file /secure/path/production.env \
  -p blessedbites-svelte \
  -f docker-compose.production.yml stop
```

Do not use `down -v`, delete volumes, remove the old container, or apply a database rollback as part of this procedure.

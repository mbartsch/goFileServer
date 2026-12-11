[caveman: aged Write/Edit input archived (1576 bytes) — use caveman_retrieve for verbatim bytes]
<<ccr:ccr_3a90e4c5b9a73fea19d9eac8cfda4d7a>>
## Managing users from the command line

`ncclone -config config.yaml user list|add|passwd|delete|enable|disable|admin`. It reads the database directly, so it works with the server stopped or running. Lost the admin password: `ncclone -config config.yaml user passwd admin`.

`ncclone -config config.yaml mount list` shows the mounts; `mount rescan [id|all]` reads a mount's whole tree now. Without it, files added or changed directly on disk or in a bucket show up folder by folder as users open them.

## Database tests

`rtk go test -count=1 ./...` uses temporary SQLite databases and file roots. Set `NCCLONE_TEST_PG` to a disposable PostgreSQL DSN to run the shared database fixtures on PostgreSQL instead. Each fixture creates and removes its own schema; the database role needs permission to create schemas. Existing schemas and the checkout's `data/` are not used. CI runs PostgreSQL on Linux and SQLite on Windows.

For live test traces, copy the `OTEL_*` settings from `start.ps1` into the test process without running that script (it starts the server). Use `OTEL_TRACES_SAMPLER=always_on` and `OTEL_SERVICE_NAME=ncclone-pg-tests`. Database test packages initialize and flush OTLP automatically, and exporter errors fail the run.

## Monitoring (OpenTelemetry)

Off by default. Set the standard OTLP variables and restart to send traces and metrics to a collector, Grafana, Jaeger and so on:

```
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318   # OTLP over HTTP
OTEL_SERVICE_NAME=ncclone                           # optional, this is the default
```

You get a span and the standard `http.server.*` metrics (duration, sizes) for every request, a `files.transfer` span for every copy or move (with file count and bytes), and a `ncclone.lock.wait` histogram showing how long requests wait for file locks. Span names hold the method and the kind of endpoint (`GET dav files`, `POST web jobs`), never file paths or user names.

## License

GNU AGPL-3.0, see `LICENSE`. If you run a modified version as a network service, you must offer its source to its users.

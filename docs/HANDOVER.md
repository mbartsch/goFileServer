# Handover — ncclone

Read this first. Then read `docs/DESIGN.md` (architecture) and `README.md` (how to run).
Last updated: 2026-12-12.

## README overview (2026-12-12)

- Replaced the archived-output placeholders at the start of `README.md` with the project title and an overview of browser access, Nextcloud desktop sync, sharing, recovery, storage and deployment options.
- Documentation only. Reviewed the introduction against the current design; `git diff --check` is clean. Runtime tests were not repeated.

## Friendly startup and CLI errors (2026-12-12)

- Fatal command errors go directly to stderr with an `Error:` prefix, preserving real line breaks in usage text. Runtime logs keep their existing structured format.
- User command syntax is checked before reading config or opening a database. Missing usernames, unknown commands and invalid `admin on|off` arguments include an explanation followed by readable usage.
- SQLite open failures identify the absolute database filename and retain the original driver error. Cannot-open/read-only errors suggest checking the database folder, file and permissions; invalid/corrupt files keep their own diagnosis. Database directories are not created automatically. Configuration and data-folder failures also name the failed startup operation for server and offline commands.
- The new CLI regressions reproduced the old failures, then passed with the repair. All 23 tests in the affected CLI/database packages and the full SQLite suite (175 tests across 14 packages) pass. `go vet ./...`, Go formatting and `git diff --check` are clean. PostgreSQL and container smoke tests were not repeated for this change; direct read-only-file reproduction on Windows was skipped.

## Should-fix audit repairs (2026-12-12)
Fixed from `pending-sec.md` items 9–13, 14, 18, 22, 27, 32, 34 (the ones confirmed open by code reading):
- **9** MOVE re-keys locks of the source (and below) to the new path; the overwritten target's locks are dropped; DELETE drops the path's locks (`lockTable.move/drop`, `dav.go`).
- **10** LOCK check and insert are one step under the lock table mutex (`lockTable.add`); a loser gets 423.
- **11** `If` header: tokens under `Not` no longer count as held (`heldTokens`).
- **12** Per-user job cap is checked and the job added under one lock (`jobSet.add`); the reservation is released on refusal.
- **13** S3 folder check cancels its listing on return. **14** S3 `Remove` returns `ctx.Err()` when a cancelled batch reports no error.
- **18** LOCK `lockroot` href built with `Handler.href` (base path and escaping).
- **22** Throttle key hashes the lowercased name (`auth.UserKey`, exported for tests).
- **27** Migration `009_lookup_indexes` (both dialects): shares recipient user/group and parent, mounts user/group.
- **32** CLI `password()` refuses an empty line (`user add` and `user passwd`).
- **34** `X-OC-MTime` must be finite and below `1<<40`. `quota-available-bytes` reports the home's `QuotaRoom` (`-3` when unlimited). Quota is the home's room for every folder, including mounts and group folders.
- Tests: `internal/dav/pending_fixes_test.go`, `cmd/ncclone/password_test.go`. `TestAccountPasswordSharesLoginThrottle` now uses `auth.UserKey`. Full suite green (SQLite). Not run: Postgres (migration 009 untested there), `-race`.
- Still open from `pending-sec.md`: 16, 17, 19, 21, 23–26, 28–31 (not verified this pass).

## Remaining pending-sec fixes (2026-12-12)
- **23** App password checked before the throttle; account-password success clears the per-user counter (`auth.Authenticate`).
- **24** Counter store errors are logged (`kvFailed`), not dropped. Still not failing closed: a Redis outage would lock every login.
- **25** IPv6 counted per /64 (`ipKey`, used by `ClientIP`, which also feeds the session IP column).
- **26** PostgreSQL migrations run under `pg_advisory_xact_lock` (`db.Migrate` wrapper, `migrate` unchanged). SQLite unchanged.
- **28** Successful account-password checks cached 60 s, keyed by HMAC of name and password with a per-process key. A hit re-reads the user by id and compares the stored hash, so change, disable and delete take effect at once. Test: `users/password_cache_test.go`.
- **30** `StartSession` ends the browser's previous session. `SweepSessions` (hourly, via `a2.prune`) deletes rows older than the session TTL.
- **17** Search walks limited to two at a time (`searchSlots`).
- **29** `mount rescan` help says run only with the server stopped.
- **31/20** `auth.hash` now delegates to exported `users.HashToken`; `LinkThrottled` uses `count`; dead `u == nil` removed; admin page loads memberships in one query (`MembershipsByUser`); `Group.record` merged into `Record`; `baseName` replaced by `path.Base`; `_ = dir` removed; three hand-rolled JSON encoders use `writeJSON`.
- **19** Test gaps: redirect (`TestLocalNextRejectsExternalURLs`), upload onto locked file (`TestChunkFinalizeHonorsDestinationLock`), `If: (Not …)` (`pending_fixes_test.go`) now covered.
- **21 part 2 (done):** `ClientIP` walks `X-Forwarded-For` from the right, past trusted proxies; the first other address is the client, unparsable hops stop the walk. Requires the proxy to append, not overwrite (not enforced). Test: `auth/auth_fixes_test.go`.
- **24 (done, narrow):** the account-password Basic branch fails closed when the counters cannot be read: `ErrUnavailable`, HTTP 503, login form "temporarily unavailable". App passwords (DB only) and the change-password page are unchanged. Test uses `kv.Broken` (new helper). Browser sessions already fail with a store outage.
- **16 measured, not changed** (temporary test, removed). Creating files ~18 ms each on this box. Folder `GET /` with N files, SQLite:
  - 2 000 files: `Children` 128 ms, page 3.6 MB, 245 ms, ~49 MB allocated.
  - 10 000 files: `Children` 822 ms, page 18 MB, 1.39 s, ~232 MB allocated.
  - Roughly linear: 100 000 files would be ~180 MB HTML, ~14 s, ~2.3 GB allocated per request. Extrapolated, not measured.
  - Paging still needs a decision (JS filter and sort act on all rows).
- **16 built (2026-12-12):** folder page paged server-side, 200 rows per page (`web/listing.go`, `home()`). Filter (`?q=`), sort (`?sort=name|size|mtime&desc=1`) and page run in Go after `FS.Children`, which still returns the whole folder: HTML and allocation are bounded, the backend listing is not. Folders always first. Filter box reloads the page after 400 ms.
  - Selection kept per folder in `sessionStorage` (`sel:<view path>`), across pages and reloads. Items keep name, URL, ETag, path, folder and move flags. Move/zip/delete work on the whole stored selection.
  - "Select all N in this folder" (`#select-folder`) sets `all`. Zip and Move are disabled in that mode. "Delete all N" posts `POST /jobs` with `{"op":"delete","all":true,"dest","q"}`. The server lists the folder with the same filter (cap `maxDeleteAll` = 100 000) and deletes each item to the trash through the job runner (`op: "delete"`, no reservation).
  - Tests: `web/listing_test.go` (filter, sort, paging, clamp; delete-all removes only matches, rejects `delete` without `all`). Full suite green on SQLite and PostgreSQL 17.
  - Not tested in a browser: page navigation, sessionStorage behaviour, select-all flow, delete-all dialog.
- **Not done, need decision:** 20/31 `escape` vs `html.EscapeString` and the `render` wrappers (left as is, same output), `sizeText` vs `humanBytes` (different units on purpose: binary vs decimal).
- Tests: `auth/throttle_key_test.go`, `users/password_cache_test.go`, `db/migrate_concurrent_test.go`. Suite green on SQLite and on PostgreSQL 17 (`postgres:17-alpine`, `--tmpfs` data, no host mounts, port 55432; container stopped after the run). The concurrent-migrate test fails without the advisory lock (duplicate `pg_type` error) and passes with it. Migration 009 ran on PostgreSQL through the suite. Not run: `-race`.

## Must-fix audit repairs (2026-12-12)

- Findings 1, 3, 4 and 7 from `pending-sec.md` are repaired: login redirects reject external URLs, account password checks share login throttling, HTML rendering sets security headers before its explicit status, and password changes report session-revocation failures without claiming sign-out succeeded.
- Updated every HTML render caller and the authentication throttle caller. Added regression coverage for root and prefixed redirects, headers as received by clients across success/error pages, shared account/login throttling, and failed session deletion on both SQL dialects.
- Finding 5 is repaired: background transfer panics are logged and become failed jobs; regression coverage proves reservations, cancellation and execution slots are released and another copy can complete.
- Finding 6 is repaired: server lifecycle waits for HTTP shutdown and janitor exit before deferred dependency cleanup, including listener failures. Shutdown errors propagate and the existing 30-second timeout force-closes connections.
- Finding 2 is repaired: chunk finalization and trash/version restoration check DAV locks against the resolved target path before mutation. Three regressions prove 423 responses preserve staged chunks, trash entries and current/version bytes, and valid lock tokens permit restoration.
- Fresh proof: full SQLite suite passed (161 tests across 14 packages) and full PostgreSQL suite passed (162 tests across 14 packages). All 10 DAV tests, 18 web security regression tests/subtests, six job tests and eight CLI tests passed. `go vet ./...`, Go formatting and `git diff --check` are clean. PostgreSQL used a dedicated tmpfs container with no host data mounts; it was removed after testing.
- All seven must-fix audit items are complete. Remaining audit findings are listed in `pending-sec.md`. No dependencies were added. Race detection and real S3/desktop integrations were not run for these repairs. The 30-second timeout itself has not been waited out in tests; handlers that ignore cancellation can continue after forced close.

## Docker packaging (2026-12-12)

- Added a Go 1.27.4 multi-stage Dockerfile with a static binary, TLS CA certificates, AGPL license, non-root UID/GID 65532, port 8080 and persistent `/data`. Default config uses the existing environment variables and SQLite. A build-context allowlist excludes local config, runtime data and tooling.
- CI now builds and smoke-tests a Linux amd64 image after Linux/PostgreSQL/race and Windows tests. PRs never publish; pushes to `master` publish development `master` and SHA tags to `ghcr.io/mbartsch/gofileserver` with the built-in GitHub token.
- `scripts/test-docker.sh` checks startup, authenticated PUT/GET, admin CLI and data persistence after replacing the container, with a read-only root filesystem. README documents build, run, config, storage ownership and registry tags.
- Integrated the newer `master` commit `a476b08` before release preparation. Fresh verification: `docker build -t ncclone:local .` produced a Linux amd64 image (56,943,841 bytes) as UID/GID 65532; `scripts/test-docker.sh ncclone:local` passed, including volume persistence across container replacement. Go build, tests (137 across 14 packages) and vet passed. The previous workflow/Dockerfile/script lint checks passed; final release-workflow validation is pending.
- `.github/workflows/release.yml` follows `mbartsch/KyroTerm@fc789b8`: manual dispatch from the default branch, serialized runs, build before release, and automatic stable patch versions starting at plain `0.0.0`. It calls the existing CI workflow, publishes the tested source as a versioned GHCR image (plus major/minor, SHA and `latest`), then creates a GitHub release with commit notes and a pull command. Publishing stays in the same workflow because tags/releases created by `GITHUB_TOKEN` do not start another workflow. The version script has isolated Git-fixture tests covering first release, plain/prefixed tags, patch increments and ignored prerelease/invalid tags.
- Workflow lint (actionlint), ShellCheck and the release-version fixture tests passed. Packaging and release automation were committed as `d70ce1f` and pushed to `master`. Initial Release run `48966066818` was cancelled before publication after the user requested native binaries too.
- Added KyroTerm's relevant native runner matrix: Linux amd64, macOS arm64 and macOS amd64. Each runner builds a CGO-free binary, checks its architecture, runs its help command, and uploads a `.tar.gz` containing the executable, license, example config and README. Release waits for these artifacts and CI, then publishes them with the Linux-only Docker image. KyroTerm's Pages and GUI installers are unrelated and are not copied.
- Native builds and explicit `linux/amd64` image platforms were committed as `e2a3d1e` and pushed to `master`; actionlint and whitespace checks passed. Release run `48966385102` passed all three native builds and the shared Windows/PostgreSQL/race checks, but the Docker readiness check failed before publication: Docker reset the first connection while the app was starting (curl exit 56). The readiness GET now retries all errors, with bounded request and total retry times; upload/download requests still fail immediately. The corrected local smoke test and ShellCheck passed. Release artifact download is restricted to `ncclone-*`, excluding Docker build records. Corrections were committed and pushed as `b9b29a7`.
- **Released `0.0.0`:** https://github.com/mbartsch/goFileServer/releases/tag/0.0.0 targets `b9b29a75eb015544f524cdc44f7e54d2833dd0ca`. Release run `48966922205` and CI run `48966920076` both completed successfully. Downloaded all three native archives and checked their GitHub SHA-256 digests, contents, OS/architecture, CGO-free build settings and source revision. The published image `ghcr.io/mbartsch/gofileserver:0.0.0` was pulled and verified as Linux amd64, UID/GID 65532, with matching version/source labels; its upload/CLI/persistence smoke test passed. Image index digest: `sha256:38a87eaa919f243eb3164a84e2a6d6691d6dd4eb2dcc68c6e2999178e7c18196`. macOS binaries are unsigned; there are no Windows release binaries or macOS Docker images.

## PostgreSQL verification (2026-12-11)
- Use a dedicated Docker PostgreSQL 17 container with tmpfs database storage and no host mounts. Never use this checkout's `data/`, running server, or another test's database/root.
- `internal/dbtest.Open` selects PostgreSQL when `NCCLONE_TEST_PG` is set and otherwise uses temporary SQLite. Each PostgreSQL fixture gets a random schema, a schema-only search path on every pooled connection, and cleanup that closes connections before dropping the schema. File roots remain `t.TempDir()`.
- Shared fixtures cover PostgreSQL in files, users, VFS, DAV, web, kv, CLI user commands, the retention janitor and client flow. This closes old PostgreSQL coverage gaps below for migrations 003–008, OIDC provider upserts, group folders, share ancestry, activity searches/paging and DB tracing. No production SQL changes were needed.
- The startup script is `start.ps1` (no `startup.ps1`). Tests use its trace endpoint `http://192.168.99.135:4318`, metrics endpoint `http://192.168.99.99:9090/api/v1/otlp/v1/metrics`, and `host.name=fondor`, with `service.name=ncclone-pg-tests` and `OTEL_TRACES_SAMPLER=always_on` for full sampling.
- Database test packages initialize and flush OTLP in `TestMain` through `dbtest.Main`. Setup, shutdown and asynchronous exporter errors fail the process; a subprocess test verifies that rejecting traces causes exit 1 despite passing assertions. The DB tracing assertion checks the INSERT span's `db.query.text`, database system, and absence of parameter values. The DAV traversal check now targets an existing sentinel outside the home root on both databases.
- Current-worktree Windows verification passed: 138 tests with PostgreSQL and live OTLP export; 137 tests with SQLite. `go build ./...`, `go vet ./...`, formatting of changed Go files and `git diff --check` passed. The PostgreSQL trace/privacy assertion exported trace `ddfca8d9d33190eb1af36c0b8bc42007` under `ncclone-pg-tests`. The disposable database's `public` schema still has zero tables.
- Linux `go test -race -count=1 ./...` passed against PostgreSQL with live OTLP export (Go 1.27.5, PostgreSQL 17). The dedicated Go container received only `cmd/`, `internal/`, `go.mod` and `go.sum`, without a host data mount. Final checks found zero leftover test schemas and zero public tables. Both dedicated containers were removed; existing server data and other test containers were not used.
- Optional S3, Redis and real desktop-client integrations were skipped; trace-backend UI ingestion was not checked. Test OTLP export and the PostgreSQL INSERT trace were verified, including the failed-export regression.

## Goal
A Nextcloud-compatible **file server only** (no collaboration apps). It must work with:
- the official Nextcloud desktop client on Windows, Linux and macOS;
- a web UI for files, shares (with expirations), users, groups and permissions;
- local login plus SSO through OIDC (Authentik first, any OIDC IdP after that);
- versioning, a trash bin, and storage on local disk and S3;
- SQLite and PostgreSQL;
- optionally Redis for cache and locking;
- optionally full generic WebDAV clients (Windows Explorer and macOS Finder, which need LOCK).

The user picked these:
- Go, as a single binary.
- Both SQLite and PostgreSQL.
- S3 as **per-user / per-folder mounts** (the `mounts` table).
- Web UI where users browse and manage their own files and shares, and admins manage users and groups.

## How to verify
```
go build ./... && go vet ./... && go test -count=1 ./...
# Postgres too (Docker):
docker run -d --rm --name ncc-pg -e POSTGRES_PASSWORD=test -e POSTGRES_DB=ncc -p 55432:5432 postgres:17-alpine
NCCLONE_TEST_PG="postgres://postgres:test@localhost:55432/ncc?sslmode=disable" go test -count=1 ./...
```
- `cmd/ncclone/e2e_test.go` drives the real HTTP stack the way the desktop client does: status, Login Flow v2, PROPFIND, PUT, chunked v2 upload, MOVE, COPY, DELETE and app-password revoke.
- `cmd/ncclone/desktop_test.go` is an extra client-behaviour test.

## Package map
| Package | Owns | State |
|---|---|---|
| `config` | YAML config: `oidc` providers, `retention`, `trusted_proxies` | done |
| `db` | SQLite/Postgres wrapper, `?` placeholders rebound to `$n`, migrations in `schema/{sqlite,postgres}/NNN_*.sql` | done |
| `kv` | TTL key/value store (sessions, login flow, throttling). DB-backed | Redis variant **not done** |
| `storage` | Byte backends: `Local` (confined by `os.Root`) | **S3 not done** |
| `files` | filecache: fileids, ETag propagation, folder sizes, reconcile with disk. `lifecycle.go` has versions, trash, cross-storage move/copy and a crash-safe `file_operations` journal | done, unit-tested |
| `users` | Users, bcrypt, app passwords, groups (`admin.go`), OIDC provisioning (`oidc.go`) | done, unit-tested |
| `auth` | Basic / app password / session cookie, throttling, same-origin check | done |
| `vfs` | **The authorization layer.** A user's view = home storage + mounts + incoming shares (`roots()`), permission bits, quota, If-Match, trash on delete | done; `dav` routes through it (step 1 done) |
| `dav` | WebDAV + chunked upload v2 | works on the **home storage only**. It calls `files` directly, not `vfs` |
| `ocs` | status.php, capabilities, user, app-password revoke | no sharing API yet |
| `web` | Login, home file browser (`static/files.js`), Login Flow v2 | no admin, shares, trash, versions or OIDC pages yet |

## Remaining work toward MVP (in priority order)
1. ~~Route `dav` through `vfs`~~ **DONE 2026-12-11**: `dav.Handler.FS`, `permissions(n,u)` in propfind.go, errors are mapped in `fail()`, DELETE goes to the trash. `uploads.go` finalizes through `store()`, which goes through vfs.
2. **DAV trashbin and versions endpoints**, which the desktop client uses when `files.undelete` and `files.versioning` are advertised:
   - `/remote.php/dav/trashbin/{user}/trash`, with restore done as a MOVE to `.../restore/` **DONE** (`dav/trashbin.go`, e2e-tested, `files.undelete` now true; no permanent DELETE/empty-trash over DAV)
   - `/remote.php/dav/versions/{user}/versions/{fileid}` **DONE** (`dav/versions.go`, `vfs.VersionsByID/OpenVersion/RestoreVersionByID`; PROPFIND, GET, MOVE to `.../restore/`; e2e-tested; `files.versioning` now true). Gap: version names are our version ids, not mtimes, and a file ID is resolved to a view path by trying home and mount/share candidates (`vfs.statByID`).
   Backend functions already exist: `files.TrashItems`, `RestoreTrash`, `Versions`, `RestoreVersion`.
3. **OCS sharing API** at `/ocs/v2.php/apps/files_sharing/api/v1/shares` (GET, POST, PUT, DELETE) and `sharees`, backed by the `shares` table. Add a public link download page at `/s/{token}` with an optional password and expiry check.
4. **Web UI pages:**
   - shares list and editor (expiry, permissions, link password)
   - trash
   - versions
   - admin: users (create, disable, quota, admin flag), groups, and mounts/S3 storages
5. **OIDC login HTTP flow.** Add `/login/oidc/{id}` and its callback, with state, nonce and PKCE, that call `users.ProvisionOIDC`. Config already exists. Library: `github.com/coreos/go-oidc/v3` + `golang.org/x/oauth2`. Test against Authentik.
6. **S3 backend** `storage/s3.go`, implementing `storage.Backend`. Use `github.com/minio/minio-go/v7`, which handles both AWS S3 and S3-compatible servers. Folders are prefix markers. `Rename` is copy + delete. Register it in `storage.Open` with `kind: "s3"`. Mounts reference it through `storages.config` JSON.
7. **Redis kv** (optional): `kv` gets a Redis implementation behind the same methods, selected by config.
8. Optional: `LOCK`/`UNLOCK`/`PROPPATCH` for Windows Explorer and Finder.

## Code-review findings still open (from the milestone-1 review)
Re-check these (step 1 is done, so vfs.mu now serializes ops and `files.transfer` rejects an ancestor dst). `vfs` now owns some of the paths involved.
- **HIGH:** MOVE or COPY onto an *ancestor* of the source deletes the source. Check `files.prepareDest` and the `vfs.transfer` path: `dst` must not be a prefix of `src`.
- `reconcile` races with concurrent writers. `vfs.mu` now serializes vfs calls, so routing dav through vfs fixes it on a single node.
- A Depth-0 PROPFIND on root never reconciles, so external on-disk changes are not seen by the client's root-ETag poll. Either run a periodic `vfs.Scan` in the janitor, or reconcile on Depth 0.
- Chunk names must be `^[0-9]{1,5}$` (1–10000) and contiguous. Require `OC-Total-Length`. Check `dav/uploads.go`; `uploads_test.go` may already cover this.
- Login throttling is keyed by IP only, so one bad client behind a proxy can lock everyone out. Key it on (ip, username).
- `localNext` open redirect: reject control characters and backslashes.
- A security review did not finish (rate limit). Run one before release.

## Conventions
- Paths are slash-separated and relative, with `""` meaning the root. `.ncc/` is reserved per storage for tmp, versions and trash.
- Every write must give the item and all of its ancestors new ETags. `files.bump` does this.
- Known limits are marked in code with `// shortcut: <limit>, <when to upgrade>`. `grep -rn "shortcut:"` lists them.

## Web UI design system (2026-12-11)

- All styling lives in `internal/web/static/app.css`, inlined into every page by the `css` template func in `web.go`. No extra request is needed, and there is no base-path issue.
- The tokens have three layers: **primitive**, then **semantic** (`--color-*`), then **component** (`--button-*`, `--input-*`, `--panel-*`). Components use only the semantic and component layers, and raw hex values appear only in the primitive blocks. To check, grep for `var(--(harbour|teal|day|amber|red|green)-` below the `:root` blocks; there should be no hits.
- The palette follows the user's own apps:
  - Dark is the default and uses Klotse "Harbour" (`G:\kube\src\klotse\ui\theme.py`).
  - Light uses Klotse "Daylight" and switches automatically through `prefers-color-scheme: light`.
  - The token layout and the monospace and sans font stacks come from KyroTerm (`E:\Documents\Craft Anything\termius\app-go\website\style.css`).
  - The accent is teal `#197f7d`. Amber is reserved for warnings and folder icons, never for the accent.
- Contrast was checked (WCAG): text pairs are at least 4.8:1 and input borders at least 3.4:1 in both modes. The script is in the session notes. To re-check, compute contrast for any new semantic pair.
- `layout.html` defines a shared `{{template "header" .}}` with nav links Files, Shares, Trash and Admin (Admin shows only when admin). The data map needs `Active`, `User` and `BasePath`.
  - **The `/shares`, `/trash` and `/admin` pages do not exist yet**, so the nav links 404 until steps 3 to 5 land.
- Not done: a visual check in a browser (the Chrome extension detached), and the shares, trash and admin templates.

## Progress log (2026-12-11, later)

DONE and tested (`go test ./...` is green):
- **vfs.Put no longer holds the global lock while reading the body.** It spools to a temp file in `DataDir` first, then locks to check conditions and commit. Before, one slow upload blocked every write.
- **Download safety.** `dav.SafeDownload` sets `nosniff`, `CSP: sandbox`, and `Content-Disposition: attachment` for everything except png/jpeg/gif/webp/pdf. It is used by DAV GET and public links. Don't bypass it for any new download path.
- **vfs tests** (`internal/vfs/vfs_test.go`), including: user, group, expired and link shares in `roots()`; read-only enforcement; MOVE onto an ancestor keeps the source (the old HIGH review item is **closed with proof**; the old `prepareDest` path has no callers left).
- **Share service** (`internal/vfs/shares.go`): `CreateShare`, `MyShares`, `DeleteShare`, `UpdateShareExpiry`, `LinkPublic`, `CheckLinkPassword`, `Link`, `LinkEntry` and `LinkChildren`.
  - Rules: the actor needs SharePermission, perms are capped at the actor's own, links are read-only, there are no self-shares, the root and `.ncc` can't be shared, expiry must be in the future, link tokens are 192-bit random, and link passwords are bcrypt.
- **Web:** `/shares` (create, list, stop sharing) and the public pages `/s/{token}[/path]` (password form, folder listing, downloads). Wrong passwords and unknown tokens count against the `Auth.Fail` throttle.
  - A link password unlock uses cookie `ncc_link` backed by a kv key `la:<sid>` that lasts 1h.
  - `main.go` creates ONE `vfs.Service` and shares it between dav and web, because its per-storage locks only work as a singleton. Keep it that way.
  - **Locks (2026-12-11):** the old global mutex is gone. `vfs/locks.go` has one lock per storage id (a size-1 channel, so a waiter gives up when its request is cancelled) plus `metaLock` (id 0) for shares, favorites, mounts and group folders. Locks are taken in ascending id order. `lockPaths` finds the storages of the view paths, locks them, finds them again and retries if they changed. `Stat` takes no lock. `Scan` locks one storage at a time. `files.Service.Lock` (set by `vfs.New`) makes `Prune` lock a storage around each removal. A hung S3 mount now only stalls requests on that mount. Still serialized: every user of one shared mount (or shared folder: the owner's storage), and SQLite writers. `TestStuckStorageDoesNotBlockOthers` proves it. NOT run: `-race` (no C compiler on this machine); run `go test -race ./...` on a machine with gcc. Favorites, `ToggleFavorite`, `CreateShare` and `UpdateSharePermissions` do their stat (possible backend call) before taking `metaLock`, so a hung mount can't hold it. `lockPaths` costs ~0.2 ms (SQLite, measured), not optimised. `TestOpposingCrossStorageMovesDoNotDeadlock` covers lock order; the `lockPaths` retry loop has no test. Known gaps: `RestoreTrash` assumes the item goes back into the storage it was deleted from; two requests started in the same instant can both pass a quota check only if they use different storages of the same owner (quota is per storage). **Update:** `lockPaths` now takes per-file path locks instead of whole-storage locks (`pathLock{sid, path}`: two locks conflict when on the same storage and one path equals, contains or lies inside the other; a request takes all its locks at once, so no deadlock). Only related files wait for each other. `s.lock(ids...)` (metaLock, prune, version/trash restore, scan) still takes whole storages. Gap: a waiter on a wide lock can starve behind a stream of small ones. Tests: `TestPathLocksOnlyBlockRelatedFiles`.

STILL TODO (in order):
1. ~~OCS sharing API~~ **DONE** (`ocs/shares.go`; `files_sharing` capability now advertised; e2e-tested). Supports GET/POST/DELETE `shares` and PUT of the expiry only, plus `sharees` search (requires a non-empty search; any logged-in user can search all users/groups: deliberate, Nextcloud-like). Link shares are always read-only. Original note: **OCS sharing API** for the desktop client: `/ocs/v2.php/apps/files_sharing/api/v1/shares` and `sharees`. Only then add `files_sharing` to `ocs.capabilities`; it is deliberately **absent** now so the client doesn't show a broken share dialog.
2. ~~Trash and Versions web pages~~ **DONE** (`web/lifecycle.go`: `/trash`, `/versions?path=`, wrappers in `vfs/lifecycle.go`). DAV `trashbin` and `versions` endpoints and both capabilities are now DONE. Original note: **Trash and Versions pages** (`/trash`, plus a Versions button in the file list), then the DAV trashbin/versions endpoints. The service calls already exist: `Files.TrashItems/RestoreTrash/Versions/RestoreVersion`. Prune retention is `version_days` and `trash_days` in config.
3. ~~Admin pages~~ **DONE**: `/admin` (`web/admin.go`, `templates/admin.html`) manages users (create, edit, quota, password reset, disable, admin flag, groups), groups and mounts (`vfs/mounts.go`: local server folders only, scoped to everyone, one user or one group, optional read-only). Tested in `vfs_test.go` and smoke-tested over HTTP (non-admins get 403). Mount deletion keeps the files and the storage row.
4. ~~OIDC login~~ **DONE (untested against a real IdP)**: `web/oidc.go`. Authorization code flow with PKCE (S256) + nonce; `state` lives in kv (10 min, single use) AND in cookie `ncc_oidc` to bind the callback to the starting browser (prevents login CSRF); discovery is lazy so an unreachable IdP doesn't stop startup; users are provisioned through `users.ProvisionOIDC` (binds provider+subject only); groups/admin come from claims (`groups_claim`, `admin_groups`, `admin_claim`); disabled users are refused. Login page lists a button per provider. Config + example in `config.example.yaml`. Tests: `web/oidc_test.go` (claim mapping, callback rejects missing/mismatched state). Config validation exists (`config.go`, tested: unique `[a-z0-9_-]` id, https issuer, client_id). TODO: verify with real Authentik; RP-initiated logout is not implemented. Original note: **OIDC login** `users.ProvisionOIDC` exists; there is NO HTTP flow yet. Look up go-oidc via Context7 before adding the dependency. Settings are still to be defined in config.
5. ~~S3 backend and Redis kv~~ **DONE, with caveats**: S3 (`storage/s3.go`, minio-go) was verified once (2026-12-11) with `TestS3Live` against iDrive e2 (eu-west-4, bucket `ncclone-908e3de6`, empty now; MinIO never tried). `cmd/ncclone/s3_test.go` (`TestS3MountFlow`, same `NCCLONE_TEST_S3` env) mounts a bucket for everyone and drives PUT (with checksum), GET, MKCOL, MOVE, COPY, overwrite, DELETE and PROPFIND through DAV: passes: run `NCCLONE_TEST_S3='{"Endpoint":...}' go test ./internal/storage -run S3Live` against MinIO first. Rename is copy+delete (not atomic); objects >5 GiB can't be copied. Admin UI can add S3 mounts (`vfs.AddS3Mount`); the secret key is stored UNENCRYPTED in `storages.config` (shortcut). S3 is mount-only; there is no S3 home storage for new users. Redis: `redis_url` / `NCCLONE_REDIS_URL` (`kv/redis.go`, verified against redis:7); TLS/cluster untested. Original note: **S3 backend** (`storage.Open` kind `s3`; the Backend interface is in `storage/storage.go`). Then optional Redis for `kv` (the interface is `kv.Store`).
6. A "Share" button in the file list (`web/static/files.js`) that prefills `/shares?path=`. The Shares page works now but needs the path typed by hand.
7. ~~Shares of a trashed file~~ **DONE, no bug**: trash keeps the filecache row id (`relocate`), so the share row survives; the recipient loses sight while it is trashed and regains it on restore (`TestTrashedSharedFolderIsHiddenAndRestoredWithShare`). Original note: what happens to shares when the shared file is trashed is untested. `shares.file_id` is `ON DELETE CASCADE`, so check what `Files.Trash`/`relocate` does to the filecache row.
8. **DONE (2026-12-11)**:
   - chunk contiguity (`dav.contiguous`, 400 on gaps)
   - `OC-Checksum` verified in `vfs.Put` (`vfs/checksum.go`: SHA1/MD5/SHA256/ADLER32, mismatch gives 400, unknown algorithm accepted unchecked, test `TestPutVerifiesChecksum`; only PUT/MOVE-final carry it, no download-side check)
   - Depth-0 PROPFIND on the root now reconciles the root folder only (deeper external changes still show when a folder is listed or via `mount rescan`; no periodic scan in the janitor)
   - throttle was already per (IP, username) and honours trusted proxies only.
   - Reconcile-vs-writer races: `vfs.mu` serializes on a single node.
   - Depth-0 root PROPFIND goes through `vfs.Refresh` / `files.Reconcile` (reconciles the root only, no per-child stats; polls queued on the lock share one reconcile when it began after they arrived, `Service.refreshed`)
   - the checksum is hashed during the copy in `vfs.Put` (`newChecksum`/`checkSum`).
   - Write files with LF endings. Still not done: the security review has not been re-run; run it before exposing this to the internet.

- **File browser now reads through `vfs`** (home, mounts and incoming shares all show up); rows have Share and Versions links. `fileItem.ViewPath` is the user-tree path; `Entry.Path` is the physical one, so never build URLs from it.
- `AGENTS.md` added at repo root: ponytail ultra, ultracave, and `rtk` shell prefix.
- Tests: 46 pass. 

- **Delegation (2026-12-11):** S3 backend (`internal/storage/s3.go`) and Redis kv (`internal/kv`) were handed to cheap sonnet/low-effort agents with exact briefs; see the token policy in `AGENTS.md`. Check this file and `go test ./...` for whether they landed; review their diffs before trusting them.

## MVP status (2026-12-11)
Implemented: desktop-client sync (Login Flow v2, WebDAV, chunked upload), web file manager, users/groups/quotas, admin mounts (local + S3), user/group/link shares (web + OCS API), trash + versions (web), OIDC SSO, SQLite/Postgres, optional Redis, `go test ./...` green (53 tests).
NOT in the MVP (next, in order): (1) DONE: DAV `versions` endpoint and both capabilities; (2) verify S3 against MinIO and OIDC against Authentik; (3) fix the open items in the first code review (list above) and act on the final security review; (4) Dockerfile/compose; (5) DONE for `/shares`, `/trash`, `/versions` and public links (`TestSharesAndTrashAreOwnerScoped`: bad input, cross-origin, bob cannot delete alice's share or restore her trash, link traversal); still untested: `groupDelete`, parts of `userUpdate`; (6) real-client test with the Nextcloud desktop app: PARTLY DONE (2026-12-11, by the owner): a small sync works. Still untested with the real client: large files and chunked upload, versions and trash restore, shares, S3/mount folders, rename/move storms, and the client's version and trash UI.

## Security review #2 (2026-12-11, sonnet agent, code reading only)
No path traversal, no cross-user DAV access, no OIDC account takeover found. FIXED (with tests in `vfs_test.go`):
- PUT spooled the body to disk before permission/quota checks (disk-exhaustion DoS): `vfs.spoolLimit` now checks first and caps the copy; the server has an `IdleTimeout`.
- An incoming share could shadow the recipient's own folder (they would upload into the sharer's folder): `roots()` renames a colliding share to `name (2)`.
- Public-link token/password failures shared the login throttle bucket: now `Auth.FailLink`/`LinkThrottled` (own bucket).
- Public folder links had broken subfolder URLs (missing `/`).
OPEN (ranked):
1. ~~Chunked upload caps~~ PARTLY FIXED: each chunk <= `uploads.max_chunk_mb` (default 1024) and all of a user's staged chunks <= `uploads.max_staged_mb` (default 20480), both in config (`dav.Handler.MaxChunk/MaxStaged`, 0 = default; 507 when exceeded; test `TestUploadLimitsAreConfigurable`). `uploads.temp_dir` (default `<data_dir>/uploads`, `config.UploadTempDir()`) moves both the chunk staging area and the temporary copy `vfs.Put` makes of every upload body (`vfs.Service.TempDir`, created on demand; `SweepUploads` also removes orphaned `put-*` spool files older than 24 h). Nothing renames those files across directories, so the path can be on another filesystem. It needs room for about 2x the biggest file. Smoke-tested on the real binary (staging folder appears there, cap enforced). Because every chunk stays staged until the closing MOVE, `max_staged_mb` is also the largest file that can be uploaded in chunks (inferred from the code, not tested at that size). Now also quota-aware (`vfs.QuotaRoom`; staged chunks count against the user's quota; no dedicated test). Assembly still spools the file a second time (so peak disk use is about 2x the file).
2. FIXED: a disabled owner's links stop (`TestLinkStopsWhenOwnerDisabled`), and re-shares die with their parent share: migration 005 adds `shares.parent_share_id` (FK, ON DELETE CASCADE), set in `CreateShare` from `Node.ShareID` (the incoming share the actor reached the item through; test `TestReshareDiesWithParent`). Gaps: a re-share's expiry is not capped to its parent's; shares that existed before migration 005 have no parent and stay; Postgres 005 untested; incoming user/group shares from a disabled owner still show for the recipient.
3. ~~sharees enumeration~~ partly fixed: min 3 characters and max 25 users per search (groups uncapped, no config switch).
4. ~~Login throttle~~ FIXED: counted per (IP, username) with a 10x higher per-IP ceiling (`auth.go`, test `TestLoginThrottleIsPerUsername`). No account-wide counter on purpose (it would let anyone lock a victim out); distributed guessing needs 2FA/captcha.
5. ~~PROPFIND body limit~~ FIXED (1 MiB).
6. `.ncc` hiding is case-sensitive: matters only on Windows/macOS hosts.
7. Not reviewed: `files.Put/MoveTo/CopyTo`, S3 backend, password/app-password hashing, dependency CVEs (`govulncheck`), a secrets scan.

- **Bug fixed (2026-12-11):** saving a user in `/admin` with an empty quota field stored quota 0 (= no space at all); empty now stores -1 (unlimited). Quota semantics: `-1` unlimited, `0` zero bytes, `>0` bytes; the form takes GB.

## Admin UI additions (done)
- Delete user (`POST /admin/users/{id}/delete`): not self, not the last enabled admin. FK cascade removes app passwords, memberships, identities, mounts and shares; trash rows are deleted too. The home storage's files stay on disk/S3 (no purge job yet).
- App passwords listed per user, revoked with `POST /admin/apppasswords/{id}/revoke`.
- Group rename (`POST /admin/groups/{id}`).
- Password reset already existed (the "New password" field on the user form).
- Mount edit (`POST /admin/mounts/{id}`): name, scope and read-only. The folder/bucket and S3 keys are not editable: unmount and re-add.
- OIDC settings on the admin page (`POST /admin/oidc`, `/admin/oidc/{id}/delete`): providers saved in table `oidc_providers` (migration 003, both dialects), active at once via `Handler.reloadOIDC` (no restart). Config-file providers stay and win on an id clash; they are read-only in the UI. Empty secret field on edit keeps the stored secret; secrets are never rendered. Secrets are stored unencrypted in the DB (same shortcut as S3 keys). Postgres migration 003 and the upsert are untested (no NCCLONE_TEST_PG here).

## User CLI (done)
`ncclone [-config f] user list|add|passwd|delete|enable|disable|admin` (`cmd/ncclone/usercmd.go`, tested in `usercmd_test.go`). It opens the database from the config and migrates it, so it works with the server stopped (the offline admin password reset: `ncclone user passwd admin`) or running. Password comes from env `NCCLONE_PASSWORD` or the first stdin line (echoed on a terminal: no x/term dependency). No remote HTTP mode: "online" means the server may be running. Known gaps: a password reset does not end existing browser sessions or app passwords; deleting a user keeps their files.

## Admin UI redesign (done)
`/admin` is now four tabs (`?tab=users|groups|mounts|sso`, `adminTab` in `web/admin.go`; a POST redirects back to its own tab). Users and mounts are tables of expandable rows (`<details>`, no JS); each row opens a compact multi-column edit form, with delete set apart. Add-forms (user, local mount, S3 mount, OIDC) are collapsed. CSS is under "admin:" in `static/app.css`. Also fixed: `.danger` buttons were white on salmon in dark mode (2.5:1), now 7.6:1; `ncclone user ...` now creates `data_dir` on a fresh install. Checked in Chrome at 1422px and (via 400px iframe) no horizontal overflow. Not checked: light theme visually, the SSO tab screenshot, keyboard walkthrough.

## Mount path edit and rescan (done)
- Editing a mount can change its path: the local folder, or the prefix inside an S3 bucket (`vfs.UpdateMount`). A changed path gets a NEW storage row (the old filecache rows would keep showing files that are gone; the old storage row stays, like after unmount). A save that leaves the path alone keeps the storage and its file ids. Shares and trash entries of files that only existed in the old path stop working. Endpoint, bucket and keys are still not editable.
- Rescan: `files.Rescan` walks every folder of a storage through `Children` (which reconciles with the backend); `vfs.RescanMount/RescanAll`. Admin: "Rescan" in each mount's edit area, "Rescan all mounts", and a "Scan it now" tick on both add forms (`adminDoN` shows "Rescan finished: N folders read"). CLI: `ncclone mount list` and `ncclone mount rescan [id|all]` (`cmd/ncclone/mountcmd.go`; `offline()` in `usercmd.go` is the shared DB opener).
- Gaps: the web rescan runs inside the request (use the CLI for huge buckets); "scan on add" picks the highest mount id (race only if two admins add at the same instant); no CLI `mount add`; rescan covers mounts only, not home storages. Not checked in a browser.

## Server folder browser (done)
"Browse server folders…" next to the folder path of the local add form and the local mount edit form. `GET /admin/browse?path=` (admin session only, `web/browse.go`) returns `{path, parent, dirs:[{name,path}], truncated}`: folder names only, max 1000, a typed path that does not exist falls back to its nearest existing parent, empty path = `/` or the Windows drive list. The script is `static/admin.js` (DOM built with textContent: folder names come from disk), loaded on the Mounts tab only. No new privilege: an admin can already mount any absolute path. Not done: S3 bucket/prefix browsing, keyboard walkthrough beyond focus moving to the first entry, light theme check.

## Group folders (done)
Admin tab "Group folders" (`?tab=folders`). A group folder is a storage the app creates under `data_dir/groupfolders/<random>` (so renames never move files), shared with groups read-only or read-write, with an optional quota. Tables (migration 004, both dialects): `group_folders(id, name unique, storage_id, quota)` and `mounts.folder_id` (nullable FK, cascade). Access = ordinary group mounts carrying `folder_id`, so permissions, ETag propagation, trash and versions are inherited; `Mounts()` hides them (`folder_id IS NULL`) so the Mounts tab stays for existing server folders. `roots()` now groups mount rows by (point, storage) with the best permission, so a user in two groups sees the folder once with the higher access (also collapses any duplicate mounts of one storage). `remaining()` enforces the folder quota (507 over WebDAV). Code: `vfs/groupfolders.go`, `web/admin.go` (`folderRow`, handlers), `files.CreateLocal`. Tested in `vfs_test.go`, `web/folders_test.go`, and by hand with curl against the real binary (alice read-write, bob read-only: 201, 403, 507, 204).
- Skipped on purpose: Nextcloud's per-group create/delete/share bits and per-folder ACLs (only read-only vs read-write), CLI for folders, rescan of folder storages, a shared trash for members (a deleted file goes to the deleter's trash).
- Known gaps: trash and versions inside a group folder are not counted in its quota (so they grow unbounded until the retention job prunes them; the trash is now shared, see "Mount trash"); deleting a folder keeps its files on disk; Postgres migration 004 untested (no NCCLONE_TEST_PG here); a group folder named like a member's own top-level item shows as "Name (2)" for that member.

## Mount trash (done)
A mount (admin mount or group folder) has ONE trash for everyone allowed to delete in it, instead of one per deleter. Trash rows were already keyed by storage, so only visibility and restore rights changed: `vfs.TrashItems` = the user's own rows plus every row in storages of mounts where the user has Delete (`mountTrashStorages`); `vfs.RestoreTrash` checks `canRestore` (home items: owner only; elsewhere: Delete right on a root over that storage, and for a share root only the user's own items, so a member removed from the group can no longer restore into the folder). Read-only members see and restore nothing. `files.TrashItems(ctx, owner, sharedStorages...)`, `files.RestoreTrash` stays owner-strict, new `files.TrashItem`/`files.RestoreItem` for the vfs-authorized case. The web Trash page and the DAV trashbin both go through these, so they show it too. `trash.OwnerID` still records who deleted it. Tested in `vfs_test.go` `TestMountTrashIsShared`; not re-run through the DAV/web layers or a real client. Gaps: the displayed original location is the deleter's view path (differs only if a member sees the mount under a renamed "Name (2)"); items deleted by a recipient inside an incoming user share still go to that recipient's own trash; no "deleted by" column.


## Web UI additions (2026-12-11)
- **Move/Copy** button per file row (`home.html` dialog `#move-dialog`, `files.js`): the user browses a destination with a breadcrumb folder picker over DAV PROPFIND (folders clickable, files listed dimmed, "+ New folder here" does MKCOL) or pastes a path (`normalizeDest` accepts "Docs", "/Docs", "Home/Docs", "/user/Docs" or a full DAV path; a real root folder named "Home" would be read as the root), Move/Copy is a segmented control and the button names the action and target; the root is labelled "Home", renamed from "My files" everywhere); it issues DAV MOVE or COPY to `/remote.php/dav/files/{user}/...` (no server change). Not run in a browser: only the DAV side is tested (e2e). No drag-and-drop. **Errors:** a 403 on MOVE/COPY now carries the reason in the body (`vfs.forbid`, wrapped `files.ErrInvalid`; `dav.fail` sends it for 403 only) and `files.js request()` shows it ("Not allowed: …"); other statuses keep the generic text. No test asserts the wording yet. **Mount roots:** COPY of a mount/group-folder/share root into another folder is allowed (`files.transfer` accepts a storage root as a copy source, `.ncc` is not copied; same-storage and move stay invalid); MOVE of a mount root and any copy/move of a folder that contains mounts stay forbidden. Tested at the files layer (`TestCopyStorageRootToAnotherStorage`), not through vfs/DAV or the browser. **Background transfers:** the dialog no longer loops DAV calls. It POSTs `/jobs` (`web/jobs.go`, JSON op/dest/paths, max 1000 items); an in-memory job set runs `vfs.Copy/Move` per item as that user on a background context, 2 jobs at a time, and `notify.js` shows a header banner (`#jobs` in `layout.html`) polling `GET /jobs` every 2 s while running, so it survives reloads and page changes; `POST /jobs/{id}/dismiss` clears a finished one, finished jobs are forgotten after 1 hour. The file page reloads once when a job it saw running finishes. Gaps: jobs are not persisted (a restart forgets them; the staged copy is safe), item-level progress only (no bytes), no cancel, errors are joined per item. Test: `TestTransferJob`; the browser flow is untested. **Progress:** a job reports files and bytes copied and pending like a file copier ("120 of 400 files copied, 280 pending · 1.2 GB of 3.4 GB"). `files.transfer` announces the tree totals through `files.WithTransferProgress` and the backends call `storage.Report` per file (local copy, S3 CopyObject, cross-storage `copyBetween`); the job sums them over the items started so far, so with several selected items the total grows as each starts. A same-storage move is a rename and reports nothing. Test: `TestTransferReportsFileProgress`. **No lock during the copy:** the web job runs `vfs.Copy/Move` with `vfs.Background(ctx)`, which gives `files.transfer` a `files.Gate`: the per-storage lock is released while the bytes are staged and verified and re-taken before the swap, where `unchangedSince` fails the item if the source or the destination changed meanwhile ("try again"). Before this a big copy held the storage lock and froze every request on that storage, including page loads. DAV COPY/MOVE still hold the lock throughout (no Background). Gaps: a quota check made before the copy can be overshot by an upload during it; the source check compares names and sizes, not content. Test: `TestBackgroundCopyDoesNotHoldTheStorageLock`.
- **Quota bar**: `vfs.Usage` (home root size and the user's quota); shown in the files footer and on `/account`. Counts the home only, not group folders or mounts.
- **Account page** `/account` (`web/account.go`, `templates/account.html`; header name links to it): usage plus change password (current password required, 10-72 chars). SSO-only users have no password and get an error. Existing sessions and app passwords stay valid after a change. Test: `TestAccountPasswordAndQuotaBar`.
- **Second batch (same day)**: all in the web UI, no new DAV code.
  - Trash: permanent delete per item and Empty trash (`vfs.PurgeTrash/EmptyTrash`, `files.PurgeTrash` shared with `Prune`; `POST /trash/{id}/purge`, `POST /trash/empty`; same authorization as restore).
  - Account: own app-password list with revoke (`POST /account/apppasswords/{id}/revoke`, only own ids, others get 404).
  - Shares: edit permissions of user/group shares (`vfs.UpdateSharePermissions`, owner only, capped by the owner's own rights, links stay read-only) and recipient search-as-you-type (`GET /shares/recipients`, 3+ letters, `static/shares.js`).
  - Files: multi-select with bulk Delete, Move/Copy and zip download (`GET /zip?path=&n=...`, streams through vfs, `web/zip.go`), drag-and-drop upload incl. folders, Upload folder button, filter box, sortable columns (current folder only, folders first), folder picker in the Move/Copy dialog (PROPFIND).
  - Browser-tested in Chrome against the real binary: filter, sort, select, zip, picker, bulk move, nested folder upload via `uploadItems`, no console errors. A fix came out of it: the 48% width rule hit the new checkbox column. NOT tested: a real OS drag-and-drop (synthetic drops carry no `webkitGetAsEntry`), the native folder chooser, keyboard walkthrough, light theme, mobile width.
  - Gaps: zip skips unreadable files silently and has no size cap; bulk actions stop at the first error ("Done n of m"); share edits do not re-cap existing re-shares of a narrowed share; no previews, no share dialog on the file row, no activity feed, no search across folders.
- **Third batch**: share dialog on each file row (`#share-dialog` in `home.html`, posts to the existing `POST /shares`, recipient suggestions via `shares.js`, which now serves any `input[data-recipients]`), and search across all folders (`GET /search?q=`, `web/search.go`: breadth-first walk through vfs, min 2 characters, 200 hits, 20000 nodes, no index). Browser-tested: search found a file 2 levels down; the dialog created a link share. Still not built: previews and the activity feed (out of scope in DESIGN.md). Still untested: real OS drag-and-drop of folders, native folder chooser, keyboard walkthrough, light theme, narrow screens.
- **Verification pass (same day)**: folder-drop walker tested in Chrome with fake `FileSystemEntry` objects that return batched reads (nested folders found); keyboard-only run with real key presses (Space selects all, Enter on bulk Delete opens the dialog with focus on Cancel, Escape closes it, nothing deleted); narrow layout simulated by applying the `max-width` rules at 400px (no overflow; fix: `.toolbar-actions` now wraps and the two inputs go full width under 560px). Light theme: looked at in Chrome by injecting the app's own `prefers-color-scheme: light` rules (bulk bar, checkboxes, sort arrow, inputs and buttons are readable; at ~1250px the toolbar wraps "Upload files" onto a second row). Cannot be automated: the OS folder chooser and a real OS drag. Known limit: empty folders inside a dropped or chosen folder are not created. The app sends an anti-framing header, so it cannot be embedded in an iframe for responsive testing.
- **Fourth batch: previews and activity (owner chose to override the DESIGN.md "out of scope" note)**.
  - Activity: migration 006 `activity(user_id, actor_name, kind, path, is_dir, created_at)`, one row per person who should see an event (the actor, plus the storage owner when someone else acted). Recorded by `vfs.note` from Put, Mkdir, Delete, Move, Copy, RestoreTrash, RestoreVersion and CreateShare; a failing insert is only logged. Page `/activity` (newest 100, nav link), retention 90 days via `vfs.Prune`. Test `TestActivityFeed`. Gaps: not recorded for purge, share edit/delete, user-share recipients, mount rescans or changes made outside the app; the owner row shows the owner's physical path; group-folder and mount events go only to the actor; no pagination; DB writes happen under the vfs lock.
  - Preview: a Preview button (shown by JS for known extensions) opens a dialog with an image, audio, video or text viewer straight from the download URL (text: first 512 KiB, shown via textContent). No PDF preview: downloads carry a sandbox CSP, so the browser viewer stays blank. No thumbnails, no server-side rendering, no editor. Browser-tested: text with a `<script>` shows as text, PNG loads, close clears the player.

## Parity pass (2026-12-11, owner asked to finish existing features "1-to-1" with Nextcloud)
Done and tested (87 tests):
- **DAV**: permanent delete in the trashbin (`DELETE .../trash/{item}` and `DELETE .../trash`); WebDAV locking (`dav/locks.go`: LOCK/UNLOCK, DAV class 2, exclusive write locks, refresh, lock-null creates the empty file, writes without the token get 423, `If:` header tokens honoured). Limits: locks are in memory (lost on restart, single node), keyed per user view (two users sharing a file do not see each other's locks), no `lockdiscovery`/`supportedlock` PROPFIND props, depth-infinity locks on collections only guard descendants by path prefix.
- **Chunked upload single spool: NOT done on purpose.** Deleting chunks while assembling would lose a client's staged upload when a later check fails (quota, If-Match); real fix needs `vfs.Put` to accept a re-readable multi-file reader. Peak disk use stays about 2x the file.
- **Shares**: a re-share's expiry is capped to its parent's at creation and on edit; shortening or narrowing a share cascades to its re-shares (`descendants` CTE in `vfs/shares.go`); shares from disabled owners no longer reach recipients (`roots()`); "Shared with you" table on `/shares` (`vfs.IncomingShares`). Pre-005 shares have no parent and are not capped.
- **Activity**: also records permanent delete, unshare, permission change; feed is paged (`?before=id`, 50 per page). Still not recorded: share expiry edits, mount rescans, events inside admin mounts/group folders reach only the actor.
- **Notifications**: migration 007, `vfs.notify` on user/group share creation (recipients, never the sharer), page `/notifications` (marks seen after render), `/notifications/count` JSON, header badge via `static/notify.js` (script lives in the `header` template because `foot` gets no data).
- **Account**: profile edit (`users.SetProfile`), browser session list with sign-out and "sign out everywhere else" (migration 008 `sessions`, `auth/sessions.go`; validation still goes through kv, the table only records ip/agent/created), password change signs out other browsers (app passwords stay, like Nextcloud).
- **Favorites**: star on each row (`POST /favorites`, `vfs/favorites.go`), `/favorites` page, button in the Files toolbar. Not exposed over DAV (`oc:favorite` / PROPPATCH), so the desktop client does not see them.
- **PDF preview**: bytes fetched and re-wrapped as a `Blob` typed `application/pdf` shown in an iframe (up to 50 MiB), because downloads carry a sandbox CSP that blanks the viewer. Verified in Chrome.
- **Thumbnails**: `GET /thumb?path=` (`web/thumb.go`): png/jpg/gif only, stdlib decode, area-average downscale to 96 px, JPEG, 12 MP and 20 MiB caps, at most 2 decodes at once (`decodeSlots`), ETag + max-age 1h. Disk cache (2026-12-11): `DATA/cache/thumbs/xx/<sha256(storage/fileid/etag)>.jpg`, written once on first view (access is checked before the cache is read, so it can't leak); keyed by file id + ETag so a move keeps it and an edit replaces it; the janitor deletes files unused for 30 days (`web.SweepThumbs`; a hit refreshes the mtime). No size cap on the cache dir. The file is read into memory before a decode slot is taken (a hung backend can't hold the slots); a file that can't be thumbnailed leaves a marker in its cache slot (`F<first>,<last>`): 404 and no retry for 4 hours after the last attempt, then retried; an attempt that fails 24 hours after the first one writes `B` (bad for good until the file changes; config `thumbnails.retry_after_hours` / `give_up_after_hours`, default 4 / 24, validated in `config.Load`, passed to `web.Handler.ThumbRetryAfter/ThumbGiveUpAfter`; only decode failures count, backend errors don't); the sweep runs hourly; a cache hit refreshes the file's age only when it is over a day old; concurrent requests for one uncached thumbnail share one decode (`singleflight`, now a direct dependency); the config check compares the effective hours (defaults filled in: `config.DefaultThumbRetryHours/GiveUpHours`). CI (`.github/workflows/ci.yml`): Linux with Postgres and `-race`, plus Windows. No WebP/HEIC/SVG. Verified in Chrome.
- **Bug found while browser-testing**: the static handler only served `files.js` and `admin.js`, so `shares.js` (recipient search) had been 404 and silently dead since it was added; fixed, and `TestStaticScriptsAreServed` now requests every `static/*.js`. Lesson: a 404 script shows no console error.
- Browser-verified against the real binary (migrations 005-008 applied to an existing DB): thumbnails, PDF preview, star persisted, share to another user, that user's badge/notification/incoming table, recipient search, account page.
Not done from the "1-to-1" list: sessions list is per-browser only (no device names), no WebP thumbnails, no favorites/locks on shared files across users, chunked-upload single spool (see above), notifications only for shares (no email/push), and everything on the first list that is out of scope (federation, encryption, office editing, multi-node).


## Roadmap (not started; design notes only, 2026-12-11)

### R1. Migrate from a remote ownCloud/Nextcloud server
- **What:** an admin (or a user, for their own account) enters the remote URL, username and an app password. ncclone copies that account's files into a local folder through the remote's WebDAV (`/remote.php/dav/files/{user}`): PROPFIND depth 1 walk, GET each file, write through `vfs.Put` with the remote mtime. No new dependency: `net/http` plus the XML types the `dav` package already has.
- **Resumable and idempotent:** a `migrations` table (id, owner, remote URL, remote user, state) and a `migration_items` table (remote path, remote etag, size, status). A re-run skips items whose etag and size are unchanged and retries failed ones. Progress and errors are visible in the admin UI and per item. A dry run only counts files and bytes.
- **Rules:** one-way and read-only on the remote side. Credentials are used for the run and not stored after it (or stored encrypted, if scheduled re-syncs are wanted). Respect quota (stop with a clear error), bandwidth limit option, and per-file size limit. Files go through `vfs`, so activity, versions and checksums work as for any upload. Verify with `OC-Checksum` when the remote sends one.
- **Not in v1:** shares, comments, tags, favorites, calendars, contacts, trash and versions of the remote. Versions could come later through `/remote.php/dav/versions`. Users must exist locally first (no automatic account creation).
- **Tests:** an e2e test that points the migrator at this server's own DAV (a second ncclone instance in the test), including an interrupted run that resumes.

### R2. Tiered storage (cold files move to a second storage, the reference stays)
- **What:** a rule says "files matching X not accessed for N days move to storage S". Example: `*.jpg`, 2 years, to the S3 mount. The `filecache` row keeps its id, path, size, ETag and share/favorite/version links, so clients, shares and file ids don't change. Only the bytes move.
- **Data model:** add nullable `filecache.tier_storage_id` and `tier_path`. Null means the bytes are at (`storage_id`, `path`) as today. Add `filecache.accessed_at`, updated on download in batches (an in-memory map flushed every minute, so reads don't write to the DB each time). A `tier_rules` table: owner scope (all, user, or one storage), glob or MIME match, min age, target storage, enabled.
- **The seam:** reads must not call `Files.Backend(StorageID).Open(Path)` directly any more. Today that pattern is in DAV GET, zip, thumbnails, previews, version restore and the chunked-upload assembly. Add one `files.Open(entry)` that picks the tier location, and move every reader onto it first. This refactor is the real cost of R2.
- **Mover (janitor job):** for each rule, select candidates by age and pattern, copy to the target, verify size (and checksum when known), set `tier_*` in one transaction, then delete the local bytes. Crash safety: the copy happens before the row changes, and an orphan blob in the target is harmless and removable. Take the storage lock (`vfs/locks.go`) only around the row update and the local delete, not around the copy.
- **Interactions to design before building:**
  - `reconcile` must not treat a tiered file as "missing on disk" and drop its row.
  - Overwrite or delete of a tiered file removes the remote blob. Move and rename only touch the row.
  - Versions and trash: decide whether old versions tier too (simplest: they follow the file's rule by their own age).
  - Reads of a tiered file stream from the target (no recall in v1). Optional later: recall on the second access within N days.
  - Quota counts tiered bytes as before. A per-storage "bytes saved locally" figure belongs in the admin page.
  - Permissions are unchanged, because the row and `vfs` stay the authority.
- **Cost and risk:** S3 egress and request cost on reads of cold files, and the target storage becoming a single point of failure for those files. Show both in the rule editor.
- **Order of work:** (1) `files.Open` seam with no behavior change, (2) `accessed_at` tracking, (3) migration and the mover with one hard-coded rule under test, (4) rules table and admin UI, (5) dry-run report ("this rule would move 12,000 files, 41 GB").

## Retention and limits (2026-12-11)
- **Retention was never run** (found by audit): `retention.trash_days` / `version_days` were read from config and never used. The hourly janitor round (`janitorTick` in `cmd/ncclone/main.go`) now calls `app.prune` -> `vfs.Prune`. 0 keeps everything forever. `files.Prune` works in rounds of 500 (`pruneBatch`) walking by id, at most 20 rounds per kind per call (`pruneRounds`, so up to 10000 versions and 10000 trash items an hour); one failing item no longer stops the rest or blocks newer ones (errors are joined and logged, and it is retried next hour). `vfs.Prune` runs the files prune first, so the activity cleanup can't block it. `TestJanitorPrunesExpiredTrash` covers the wiring and `TestPruneBatchesAndSurvivesFailures` the caps and the failure case. Caps are not config (shortcut). One shared loop (`files.pruneEach`) serves versions and trash: a round where every item failed stops the walk (backend down), the returned error names the first 3 failures plus a count, and the janitor gives prune 10 minutes (`janitorTick`), the rest waits for the next hour. `TestPruneTrashBatchesAndStopsWhenBackendIsDown` covers it.
- Web UI and OCS request bodies are capped at 1 MiB (`limitBodies`); `/remote.php/` (DAV, uploads) is exempt.

### R3. Move/Copy dialog for users (DONE 2026-12-11)
- Done: Move/Copy from the web UI with a breadcrumb folder picker or pasted path, "Home" root, conflict choices (skip, keep both, replace), background jobs with a banner, progress by files and bytes, cancel, pending rows, locks per file, batched fsync and parallel small-file copies. See "Web UI additions", "Transfer conflicts", "Cancel and temp cleanup" and the copy sections below.
- The old R3 text (admin imports files from the server's disk into a user's tree, with dry run and a Move that deletes the source) was a misreading and was not built. If still wanted, make it a new item R4.

## Security review fixes (2026-12-11)
An opus security review found no critical or high issues. Fixed:
- **M1** re-shares now stand on the access they came from: `validSharesCTE` (`vfs/shares.go`) is used by `roots()` and `LinkPublic`. A re-share dies when its parent share is gone, expired or its owner disabled, when the re-sharer left the recipient group, and when the file is no longer inside the parent's file. `TestReshareDiesWhenItsSourceAccessIsGone`. Cost: one recursive query per `roots()` call (small share tables only; measure if shares reach the thousands).
- **M2** PROPFIND: at most 256 distinct property names (`maxPropNames`), duplicates dropped; the chunk-listing body is capped at 1 MiB.
- **M3** Login Flow start: 20 starts per IP per 15 minutes (`Auth.FlowStartAllowed`), stored User-Agent cut to 200 bytes, `next` over 2 KiB is ignored.
- **M4** a request with an `Origin` header must be same-origin even with Basic auth (cached browser credentials); desktop clients send none.
- **L1** chunk PUT rechecks the staged total after writing and drops the chunk if parallel PUTs overflowed the cap (507, the client retries).
- **L2** web and OCS requests get one minute to send their body (`limitBodies`); DAV is exempt.
- **L3** HTML pages send a CSP (`default-src 'self'`, inline styles allowed, no inline scripts) and `nosniff`. Inline `onsubmit` handlers are gone: use `data-confirm` on a form (`static/confirm.js`); `TestConfirmFormsDoNotUseInlineHandlers` keeps it that way. Not browser-checked: if a page misbehaves, look at the console for CSP violations first.
- **L4** zip skips names with a backslash or `.`/`..` (`zipSafeName`). **L5** `S3.List` skips such names (`listableName`).
- Not fixed (documented): sessions and app passwords survive a password change; klauspost/compress CVE is not reachable (test-only dependency of minio-go).
- Not reviewed: users/groups admin handlers, group-folder and mount add/update, `web/account.go`, version/trashbin MOVE bodies.

## OpenTelemetry (2026-12-11)
- `internal/telemetry`: `Setup` installs OTLP/HTTP trace and metric exporters only when an `OTEL_EXPORTER_OTLP_*ENDPOINT` variable is set (everything else, such as service name or headers, comes from the standard `OTEL_*` variables); otherwise the global providers stay no-ops. `Middleware` (otelhttp) wraps the whole handler in `cmd/ncclone/main.go` `run`, outside `StripPrefix`, and is only added when enabled. Span names are method plus endpoint kind, never the path (user and file names).
- Custom signals: `files.transfer` span (move flag, files, bytes, errors) and the `ncclone.lock.wait` histogram (`vfs/locks.go`, recorded on every lock acquire).
- New dependencies: otel, otel/sdk, sdk/metric, otlptracehttp, otlpmetrichttp, otelhttp (go.opentelemetry.io; pulls in grpc and protobuf modules).
- Not done: DB query spans, per-job metrics (queue depth, running jobs), Prometheus pull endpoint, log export, gRPC transport. Tested: unit tests only (`telemetry_test.go`), not against a live collector.

## Transfer conflicts and pending rows (2026-12-11)
- **Name already exists:** the Move/Copy dialog knows the destination listing (the picker's PROPFIND), so before starting it shows an "Attention" box when selected names already exist there, with Skip (default), Keep both (name "x (2).ext") and Replace (files only: hidden when any clash is a folder, because replacing a folder would delete its content; old file versions are kept). The choice goes to `POST /jobs` as `conflict`; the server applies it per item in `resolveName` (`web/jobs.go`) and never trusts the page: an unknown value is a 400, a stale listing still gets the policy, a folder under "replace" is skipped. Skipped items are counted (`skipped`) and shown in the banner. Test: `TestTransferJobConflicts`.
- **Pending rows:** while a job runs, the destination folder's page shows a row per unfinished item ("name — copying: 120 of 400 files, 1.2 GB of 3.4 GB (not counted in your usage until it finishes)", later items "waiting"), and reloads when an item finishes. The data stays staged in `.ncc/tmp` until the swap, so the bytes are not in the listing or the quota meanwhile. Gaps: the usage bar does not include in-flight bytes, and the quota is checked before the copy, not reserved; browser flow untested.

## Cancel and temp cleanup (2026-12-11)
- **Cancel:** the banner shows Cancel on a running job (`POST /jobs/{id}/cancel`, owner only). It cancels the job context; local and cross-storage copies check it before every file, so it stops at the next file (one huge file finishes first). The item in progress is rolled back by `files.transfer`'s failure path (runs with `WithoutCancel`: removes the staging folder `.ncc/tmp/<op>` and the operation row); finished items stay, the rest are not started; state `cancelled`. S3 server-side copy is not interruptible mid-object. Test: `TestCancelledCopyLeavesNothingBehind`.
- **Temp cleanup:** staging is removed on success (`cleanupTransfer`) and on failure/cancel (`rollbackTransfer`). `Recover` replays `file_operations` after a crash; it runs at startup (see "Recover at startup" below). See "Staging sweep" below.
- **Staging sweep (2026-12-12, done):** `files.SweepStaging` (`files/lifecycle.go`) runs in the hourly janitor (`a2.prune` in `cmd/ncclone/main.go`). It removes `.ncc/tmp/<id>` folders of local storages that have no `file_operations` row and are older than 24 h; folders with a row are left to `Recover`. Test: `TestSweepStagingRemovesOnlyUnownedOldFolders`. Full suite green.
- **Recover at startup (2026-12-12, done):** `newServer` (`cmd/ncclone/main.go`) calls `fs.Recover` before any request. A failure is logged (`slog.Error`), not fatal: the rest of the server runs and the unrecovered rows wait for the next start. Only the first failing operation stops that run of `Recover`. Full suite green. No CLI `recover` command: it would race live transfers in the server process (same hazard as `mount rescan`); add only with the server-stopped check.

## Batched fsync for small files in copies (2026-12-11)
- `files.transfer` runs the copy under `storage.WithSyncBatch`: `Local.Write` skips its per-file fsync for files up to 1 MiB (`smallFile`) and queues them; the queue is fsynced after every 64 files (`batchFiles`) and once more (`syncs.Flush`) before the staged copy is verified and swapped in. Larger files, and uploads/PUT/anything outside a transfer, keep the per-file fsync as before. S3 ignores it. The files are renamed into the staging folder before they are synced, which is safe because the commit is the later swap and a crash earlier is rolled back by `Recover`. Windows needs a write handle to fsync (`OpenFile O_WRONLY`). Constants are not config (shortcut). Test: `TestSyncBatchDefersSmallFilesOnly`. Not measured.

## Parallel small-file copies (2026-12-11)
- Copies of folders copy files up to 1 MiB (`storage.SmallFile`) on up to 4 workers (`files.copyWorkers`, fixed) while folders and bigger files go inline in order. `storage.Group` (`storage/parallel.go`) hands a job to a free worker from a pool carried in the context (`WithWorkers`, set in `files.transfer`) and runs it inline when none is free, so concurrency is bounded across the whole tree and cannot deadlock. Used by `Local.Copy` and `copyBetween` (cross-storage); S3 server-side copy is still sequential. Thread safety: `SyncBatch` has a mutex, and the progress callback is serialized in `trackTransfer`. After a failure no new jobs start, running ones finish, then the first error returns and the usual rollback runs. Test: `TestParallelCopyOfManySmallFiles`. Not measured, and no setting for the worker count.

## Next steps (2026-12-11, in order)
1. (Done: the transfer UI was tried in a browser by the owner.)
2. (Done 2026-12-12: `.ncc/tmp` orphan sweep and `Recover` at startup, see "Temp cleanup".)
3. (Done: quota reservation, in-flight bytes in the usage bar, speed and ETA; see below.)
4. R1 migration from a remote server, then R2 tiered storage.
5. Later: persist jobs, parallel S3 copies, worker/fsync settings, DB spans and job metrics, Prometheus endpoint.

## Quota reservation, in-flight usage and speed (2026-12-11)
- **Reservation:** `vfs.Reserve` (`vfs/reserve.go`) runs when a web job starts: it sums the sizes of the sources (moves inside one storage need none), refuses with 507 and a message when they exceed the free quota, and otherwise holds those bytes per destination storage. `remaining()` subtracts every hold, so uploads (web, DAV) and other jobs cannot take the space; the job's own transfers get their hold added back (`Reservation.With` in the job context). Each finished, failed or skipped item releases its size, and `Done` releases the rest. Holds are in memory: a restart forgets them, which is safe because the staged data is rolled back too.
- **Usage bar:** the files footer adds "(+X being copied)" while holds exist (`Service.Held`). The account page does not show it yet.
- **Speed:** a job keeps a smoothed bytes-per-second (`measure`, updated at most once a second, 0.6/0.4 average) and the banner shows "45 MB/s · about 2 min left". It moves in steps (a file counts when finished, so one huge file shows nothing until it ends), and the estimate covers only the items started so far.
- Gaps: quota is checked against the whole size up front, replacing an existing file is not credited; S3 and group-folder quotas are held the same way but untested with real S3. Test: `TestReservationHoldsQuotaForOtherWritersOnly`.

## Database tracing (2026-12-11)
- `db.Open` now goes through `otelsql` (github.com/XSAM/otelsql) for both SQLite and PostgreSQL (`db.traced`): every query and transaction is a span with `db.system` and the statement text (placeholders only, never argument values; test `TestQueriesBecomeSpansWithoutArguments`), and the pool reports `db.client.*` metrics. No per-row spans. Costs next to nothing without an exporter. Verified with SQLite only; the PostgreSQL path (driver `pgx`, `db.system=postgresql`) builds but was not run because no Postgres was reachable.

## Activity page (2026-12-11)
- 100 rows per page, times with seconds. `← Newer` / `Older →` use id cursors (`before`, `after`); `vfs.Activity(ctx, u, limit, before, after, q)` fetches limit+1 to detect another page (ascending for `after`, then reversed). Search box `?q=` matches item path, person or action (case-insensitive substring, LIKE wildcards escaped) and is kept while paging. Tests: `TestActivityPaging` (older, newer, search, no hits) on SQLite; the PostgreSQL query (`LOWER(..) LIKE .. ESCAPE`) is untested.

## Review fixes (2026-12-11, ponytail review items 1, 5, 6, 7, 8)
- **Cancel while queued:** the job context and its cancel are made in `jobStart`; `run` waits for a slot with a select on that context, so Cancel works before the job starts (it ends `cancelled`, nothing moved). Test: `TestCancelQueuedTransfer`.
- **Reloads:** the destination page reloads for finished items at most once per 30 s (`showPending` in `notify.js`), plus once when the job ends.
- **Activity search:** queries use plain id ranges on the existing `activity_user (user_id, id)` index (the old `(? = 0 OR id < ?)` form could keep the planner from seeking). A search reads at most `activitySearchWindow` (20000) rows; when it stops there it returns the id to continue from, and the page offers Older/Newer to search further ("Only part of your activity was searched"). No substring index added: a B-tree cannot serve `LIKE '%x%'`; a trigram index (PostgreSQL `pg_trgm`, needs the extension; SQLite FTS5 trigram table plus triggers) is the next step if searches are still slow. Test: `TestActivitySearchStopsAtItsWindow`.
- **Reservation and conflicts:** `vfs.Reserve` takes the conflict policy: replace credits the file it replaces, skip needs nothing for an existing name (a folder is never replaced, so it counts as skipped), rename needs the full size. Test: `TestReserveCountsConflictPolicy`.
- **Pasted paths:** `normalizeDest` no longer drops a first folder named like the user; only a WebDAV path or URL (`…/remote.php/dav/files/<user>/…`) is stripped up to the user name. A leading `Home/` is still read as the root.

## Shared test databases and review fixes (2026-12-11, uncommitted)
Note: the working copies of this file and README.md were found zeroed (all NUL bytes) at session start; they were restored from the git index, so notes written after the last `git add` were lost. This section rewrites them from the diff.
- **`internal/dbtest`:** `Open(t)` gives each test its own SQLite file, or, when `NCCLONE_TEST_PG` holds a DSN, a fresh PostgreSQL schema (`ncc_test_<random>`, set as `search_path`, dropped on cleanup), so the whole suite runs on both databases without touching existing tables. `Main(m)` (used as `TestMain` in every package with DB tests) sets up OTLP export when `OTEL_EXPORTER_OTLP_*` is set and fails the run when an export fails. All DB tests now use it.
- **Sessions:** a browser session is valid only while its `sessions` row exists (`auth.Authenticate`); `StartSession` fails if the row cannot be written. `users.RevokeAccess` deletes all sessions and app passwords; it runs after an admin password reset (web admin and `ncclone user passwd`). Test: `TestRevokeAccessSignsOutEverywhere`.
- **App passwords:** `last_used` is written at most once an hour (every client request checks it; the write queued behind SQLite's single writer). Test: `TestAppPasswordLastUsedWrittenHourly`.
- **User-facing errors:** `files.Reason` carries a fixed safe text; `files.UserMessage` returns only that, so a joined system error (paths, rollback failures) never reaches DAV or job banners. `vfs.forbid` and the transfer errors use it. Test: `TestUserMessageHidesJoinedErrors`.
- **Jobs:** at most 50 running or queued jobs per user (`maxJobsPerUser`, 429). A job stops before the next item when the account was disabled or deleted. Tests: `TestJobCapPerUser`, `TestJobStopsForDisabledAccount`.
- **Reserve:** a folder replacing a file is credited the file's size (it was counted as skipped). Test in `TestReserveCountsConflictPolicy`.
- Verified: `go vet`, `go test ./...` on SQLite (137 passed). Not run here: PostgreSQL, `-race` (this machine has no gcc; cgo cannot use MSVC; CI runs both on Linux).
- README.md: its unstaged edits were lost too and are not reconstructed.

# Change Log

## [master](https://github.com/arangodb/go-driver/tree/master) (N/A)
- Switch to Go 1.26.12 to fix security issues in net/http and net/http/httputil (GO-2026-7052, GO-2026-7051, GO-2026-7049)
- Bump golang.org/x/net to v0.64.0 to fix the same trailer and IDNA CPU usage issues (GO-2026-7052, GO-2026-7051). golang.org/x/text moves to v0.44.0 and golang.org/x/sys to v0.50.0 with it.
- Fix: `NewJWTAuthWrapper` logs in again when `ReadDocuments`, `DeleteDocuments` or any other call gets HTTP 401 as an error, e.g. after the JWT expired. A request is repeated once, and only when ArangoDB's authentication layer rejected it (`errorNum` 11); a 401 from a Foxx service, a network error, or a failed response decoding is never repeated, so writes are not applied twice. `RetryOn503` and `AsyncConnectionWrapper` now return the response together with the error.
- Fix: `NumberOfServers` returns the server counts and cleaned out servers sent by ArangoDB instead of an empty result, so `IsCleanedOut` reports `true` for a cleaned out DB-Server.
- Add `ShutdownWithOptions`, which can remove the server from its cluster (`ShutdownOptions.RemoveFromCluster`). `Shutdown` is unchanged.
- Breaking: `ClientAdmin` (and therefore `Client`) now includes `ShutdownWithOptions`. Existing implementations of these interfaces must add that method.
- Switch to Go 1.26.11 to fix the HTTP/1 MaxBytesReader header race in net/http (GO-2026-6859, CVE-2026-97054)
- Bump golang.org/x/net to v0.62.0 to fix the HTML parser denial of service (CVE-2026-78661). golang.org/x/text moves to v0.43.0 and golang.org/x/sys to v0.49.0 with it.
- Switch to Go 1.26.10 to distrust compromised eMudhra intermediate certificates in crypto/x509 (GO-2026-6809, CVE-2026-111943)
- Graphs: create requests send `isSmart` and `isDisjoint` under `options`, matching the named-graph HTTP API.
- Switch to Go 1.26.9 and bump golang.org/x/net to v0.60.0 to fix the HTTP/2 HPACK encoder race (GO-2026-6617, CVE-2026-97032)
- Fix `Version.CompareTo` so catalog hotfixes (`3.12.11-1`) and image/server hotfixes (`3.12.11.1`) compare equal, and both compare as newer than `3.12.4`.
- Fix: `NewJWTAuthWrapper` now always calls `/_open/auth` after HTTP 401 instead of reusing a cached JWT whose `exp` is still in the future (e.g. JWT secret reload).
- Vector index: ArangoDB 3.12.10 support — optional/scaling `nLists` (`*VectorNLists`; use `NewVectorNLists(n)` for a fixed count), `numberOfDocsPerCentroid`, factory `{}` placeholder, per-shard `shards`/`resolvedNLists` via `IndexesWithOptions` (`withHidden`), `fields`/`storedValues` on vector responses, and `ErrQueryVectorIndexNotReady` (1555).
- Breaking: `CollectionIndexes` now includes `IndexesWithOptions`. Existing implementations of this interface must add that method. `Indexes` is unchanged.
- Tests: run v3 integration jobs against `arangodb/core-preview:4.0-nightly` with Starter `0.20.0-preview-16` (4.0 server-only image). v2 stays on `enterprise-preview:latest`.
- Replication: remove APIs gone in ArangoDB 3.12.10+ (applier methods, `StartReplicationSync`, `GetReplicationServerId`, and related types); see `MIGRATION.md`. WAL server identity type renamed to `ReplicationServer`.
- Switch to Go 1.25.13 to fix standard library security issues (GO-2026-6218, GO-2026-6090, GO-2026-5972, GO-2026-5026)
- Switch to Go 1.25.12 to fix Encrypted Client Hello privacy leak in crypto/tls (GO-2026-5856)
- Replication: stop using DBserver forwarding for inventory and logger-state (server allows it only for batch/dump); LoggerState is not supported on Coordinators
- Switch to Go 1.25.11 to fix security issues in the standard library (GO-2026-5039, GO-2026-5037)
- v3 module baseline: introduced `github.com/arangodb/go-driver/v3`, aligned with ArangoDB 4.0 API removals/field updates, and added v3 test suite wiring.
- Build/test infrastructure: added v3 make/CI support, including v3 test targets and CI image/release matrix updates.


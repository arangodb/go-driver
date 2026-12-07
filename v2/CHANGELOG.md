# Change Log

## [master](https://github.com/arangodb/go-driver/tree/master) (N/A)
- Docs: ship a version-matched Agent Skill for writing applications with the driver in `skills/arangodb-go-driver-v2/` (included in the module download), and add `arangodb` package documentation with a getting-started example. The README, `examples/README.md`, the `arangodb` and `connection` package docs, and the `Client`, `Database`, `DatabaseGraph`, `DatabaseCollection`, `Collection`, `CollectionDocumentImport`, `DatabaseQuery`, `CreateCollectionPropertiesV2`, `GraphDefinition`, `Authentication`, `NewClient`, connection (`NewHttpConnection`, `NewHttp2Connection`, `DefaultHTTPConfigurationWrapper`, `DefaultHTTP2ConfigurationWrapper`) and authentication (`NewBasicAuth`, `NewJWTAuthWrapper`, `NewHeaderAuth`, `NewSSOAuthWrapper`) docs point coding agents to the skill, with a command that prints it.

## [2.5.0](https://github.com/arangodb/go-driver/tree/v2.5.0) (2026-12-17)
- Switch to Go 1.26.12 to fix security issues in net/http and net/http/httputil (GO-2026-7052, GO-2026-7051, GO-2026-7049)
- Bump golang.org/x/net to v0.64.0 to fix the same trailer and IDNA CPU usage issues (GO-2026-7052, GO-2026-7051). golang.org/x/text moves to v0.44.0 and golang.org/x/sys to v0.50.0 with it.
- Fix: `NewJWTAuthWrapper` logs in again when `ReadDocuments`, `DeleteDocuments` or any other call gets HTTP 401 as an error, e.g. after the JWT expired. A request is repeated once, and only when ArangoDB's authentication layer rejected it (`errorNum` 11); a 401 from a Foxx service, a network error, or a failed response decoding is never repeated, so writes are not applied twice. `RetryOn503` and `AsyncConnectionWrapper` now return the response together with the error.
- Fix: `NumberOfServers` returns the server counts and cleaned out servers sent by ArangoDB instead of an empty result, so `IsCleanedOut` reports `true` for a cleaned out DB-Server.
- Add `ShutdownWithOptions`, which can remove the server from its cluster (`ShutdownOptions.RemoveFromCluster`). `Shutdown` is unchanged.
- Breaking: `ClientAdmin` (and therefore `Client`) now includes `ShutdownWithOptions`. Existing implementations of these interfaces must add that method.

## [2.4.2](https://github.com/arangodb/go-driver/tree/v2.4.2) (2026-11-26)
- Switch to Go 1.26.11 to fix the HTTP/1 MaxBytesReader header race in net/http (GO-2026-6859, CVE-2026-97054)
- Bump golang.org/x/net to v0.62.0 to fix the HTML parser denial of service (CVE-2026-78661). golang.org/x/text moves to v0.43.0 and golang.org/x/sys to v0.49.0 with it.
- Switch to Go 1.26.10 to distrust compromised eMudhra intermediate certificates in crypto/x509 (GO-2026-6809, CVE-2026-111943)
- Graphs: create requests send `isSmart` and `isDisjoint` under `options`, matching the named-graph HTTP API.
- Switch to Go 1.26.9 and bump golang.org/x/net to v0.60.0 to fix the HTTP/2 HPACK encoder race (GO-2026-6617, CVE-2026-97032)
- Fix `Version.CompareTo` so catalog hotfixes (`3.12.11-1`) and image/server hotfixes (`3.12.11.1`) compare equal, and both compare as newer than `3.12.4`.

## [2.4.1](https://github.com/arangodb/go-driver/tree/v2.4.1) (2026-09-17)
- Fix: `NewJWTAuthWrapper` now always calls `/_open/auth` after HTTP 401 instead of reusing a cached JWT whose `exp` is still in the future (e.g. JWT secret reload).

## [2.4.0](https://github.com/arangodb/go-driver/tree/v2.4.0) (2026-09-11)
- Vector index: ArangoDB 3.12.10 support — optional/scaling `nLists` (`*VectorNLists`; use `NewVectorNLists(n)` for a fixed count), `numberOfDocsPerCentroid`, factory `{}` placeholder, per-shard `shards`/`resolvedNLists` via `IndexesWithOptions` (`withHidden`), `fields`/`storedValues` on vector responses, and `ErrQueryVectorIndexNotReady` (1555).
- Breaking: `CollectionIndexes` now includes `IndexesWithOptions`. Existing implementations of this interface must add that method. `Indexes` is unchanged.
- Replication: deprecate APIs removed in ArangoDB 3.12.10+ (`GetApplierConfig`, `UpdateApplierConfig`, `ApplierStart`, `ApplierStop`, `GetApplierState`, `MakeFollower`, `StartReplicationSync`, `LoggerFirstTick`, `LoggerTickRange`, `GetReplicationServerId`); related tests skip from 3.12.10.
- Switch to Go 1.25.13 to fix standard library security issues (GO-2026-6218, GO-2026-6090, GO-2026-5972, GO-2026-5026)
- Switch to Go 1.25.12 to fix Encrypted Client Hello privacy leak in crypto/tls (GO-2026-5856)
- Connection: added optional `ArangoDBConfiguration.HostHeader` so clients can dial an IP/URL host while sending a different HTTP `Host` (e.g. ingress / virtual hosts).
- Tests: added v2 Kubernetes resiliency and Toxiproxy suites (kind + kube-arangodb + ingress-nginx) with shared multi-driver runner docs.
- Replication: stop using DBserver forwarding for inventory and logger-state (server allows it only for batch/dump); LoggerState is not supported on Coordinators
- Switch to Go 1.25.11 to fix security issues in the standard library (GO-2026-5039, GO-2026-5037)
- Tests: added v2 Kubernetes integration test support using kind, kube-arangodb, and ingress-nginx.
- Switch to Go 1.25.10 and bump golang.org/x/net to v0.53.0 to fix security issues (GO-2026-4971, GO-2026-4918)
- CircleCI: optional `publish-release` workflow to cut a GitHub release from CI using pipeline parameter `publish` (Make target, e.g. `release-v2-patch` or `prerelease-v2-minor`); see `.circleci/config.yml`.

## [2.3.0](https://github.com/arangodb/go-driver/tree/v2.3.0) (2026-04-30)
- Metrics API: added `Metrics` (`GET /_admin/metrics`) for 4.0+ and deprecated `GetMetrics` (`GET /_admin/metrics/v2`).
- ArangoDB 4.0 deprecations: documented additional deprecations on master, including replication `LoggerFirstTick`/`LoggerTickRange` and `ClusterStatistics`, so users can discover all v4.0-related deprecations.
- Tests: `test/cluster.sh` passes `javascript.startup-options-allowlist=.*` for ArangoDB 3.12.9+ `require("internal").options()` in JS transactions
- Fix `Version.CompareTo` for pre-release patch suffixes (e.g. `-nightly`) by comparing the numeric patch instead of the full sub-version string
- Add `DontFollowRedirect` fields to HTTP connection configuration
- Switched to Go 1.25.8 to fix a security vulnerability
- QueryProperties: Added slowStreamingQueryThreshold field
- RunningAQLQuery: Added exitCode (slow queries), modificationQuery, and warnings
- QuerySubOptions/ExplainQueryOptions: Added usePlanCache, failOnWarning, fullCount, maxNodesPerCallstack, maxWarningCount, profile, and other missing options
- CollectionDocumentImportOptions: Added overwriteCollectionPrefix, ignoreMissing, details fields
- KeyGeneratorType: Added support for 'uuid' and 'padded'
- License: Added diskUsage and upgrading fields for Community Edition dataset limits
- DatabaseSharding: Added support for "flexible" value
- ServerHealth: Added LastAckedTime, Timestamp, SyncTime for Coordinators/DB-Servers
- Vector index: Added 3.12.9+ trainingState/errorMessage response support; EnsureVectorIndex now forwards the `inBackground` option when set
- Switch to Go 1.25.9 to fix security issues in the standard library (GO-2026-4870, GO-2026-4946, GO-2026-4947)
- Implement TLS dialing with InsecureSkipVerify for h2 support

### Deprecations and Removals (v2.x, in preparation for ArangoDB v4.0)
- CollectionStatus and collection status/statusString: Only values 3 (loaded) and 5 (deleted) are in use; other status values and status/statusString properties deprecated (may be removed in v4.0)
- minReplicationFactor: Deprecated, use writeConcern instead
- QueryOverwrite (AQL queries): Deprecated, will be removed in v4.0
- CollectionDocumentCreateOptions.Overwrite: Deprecated, will be removed in v4.0
- KeyGeneratorType: Deprecated types not in docs
- EngineType: 'mmfiles' is deprecated/removed
- Consolidation policy 'bytes_accum': deprecated for inverted indexes (per devel inverted index API docs); not deprecated for ArangoSearch views
- CacheRespObject: Reviewed for missing fields per API docs
- Foxx, User-defined AQL functions (UDFs), JavaScript Transactions, Foxx Queues, /_api/tasks, Task/TaskOptions: Deprecated, will be removed in v4.0. Deprecation comments added on: ClientFoxx, ClientFoxxService, Manifest; CreateUserDefinedFunction, DeleteUserDefinedFunction, GetUserDefinedFunctions, UserDefinedFunctionObject; TransactionJS, TransactionJSOptions; ClientTasks, Task, TaskOptions; ExecuteAdminScript; ServerStatusResponse.FoxxApi, CoordinatorInfo.Foxxmaster/IsFoxxmaster; replication ApplierConfig.IncludeFoxxQueues
- CollectionDocumentImportOptions: Deprecated/removed legacy fields as per API docs
- CreateGraphOptions: Only 'satellites' is valid; others moved to GraphDefinition
- Fulltext index type: Deprecated, will be removed in v4.0. minLength option is only used for fulltext indexes. FulltextIndexType constant added (deprecated); MinLength and fulltext-related comments in collection_indexes.go and client_admin_cluster.go
- DatabaseSharding: Both "" and "flexible" supported for creation; server response checked
- EdgeDetails: $label clarified as user-defined
- ExplainQueryOptions: Deprecated/removed legacy options, added missing ones
- KeyOpts.LastValue: Used internally only
- LicenseStatus: 'expired' not used; added diskUsage, upgrading if missing
- Enterprise Edition features: Now available in Community Edition (v3.12.5+); docs/comments updated.  Comments updated across graph (SmartGraph, Satellite, IsSmart, IsDisjoint, Satellites), query options (AllowDirtyReads, SatelliteSyncWait, SkipInaccessibleCollections, EnterpriseOnly), collection opts (IsSmart, SmartJoinAttribute, SmartGraphAttribute), ArangoSearch/views (OptimizeTopK, PrimarySortCache, PrimaryKeyCache, Nested, Cache), inverted index (OptimizeTopK, Nested), backup (Force), and shared (PrimarySort Cache)
- ServerStatusResponse: 'mode' deprecated, use 'operationMode'
- ServerHealth: LastHeartbeatAcked, LastHeartbeatSent, LastHeartbeatStatus deprecated (not returned by current server, older format)
- ServerInformation: 'writeOpsEnabled' is deprecated
- ServerRole: SingleActive and SinglePassive deprecated (Active Failover removed in v3.12.0)
- SetCollectionPropertiesOptionsV2: 'journalSize' is deprecated (no longer existent since v3.7; MMFiles removed)
- Collection option fields: IsVolatile, DoCompact, IndexBuckets, JournalSize are deprecated

## [2.2.0](https://github.com/arangodb/go-driver/tree/v2.2.0) (2026-02-17)
- Add endpoint to fetch deployment id
- Add ARM Support for V2 testcases 
- Set TESTV2PARALLEL from 1 to 4
- Disabled V8 related testcases in V1 and V2
- Added new ConsolidationPolicy attributes to support updated configuration options for ArangoSearch Views properties and Inverted Indexes
- Add Vector index feature
- Add Len() method to response readers for bulk CRUD operations; add ReadAll() helpers; improve thread-safety with mutexes; fix OldObject/NewObject pointer reuse in readers
- Add shutdown endpoints to v2
- Switch to Go 1.24.11
- Switched to Go 1.24.13 to fix a security vulnerability
- Modified Test_UserCreation test case to use parallel execution and replaced hardcoded usernames with dynamically generated values.

## [2.1.6](https://github.com/arangodb/go-driver/tree/v2.1.6) (2025-11-06)
- Add missing endpoints from replication
- Add missing endpoints from monitoring
- Add missing endpoints from administration
- Add missing endpoints from cluster
- Add missing endpoints from security
- Add missing endpoints from authentication
- Add missing endpoints from general-request-handling
- Add benchmark tests for v1 and v2 to compare performance
- Switch to Go 1.24.9

## [2.1.5](https://github.com/arangodb/go-driver/tree/v2.1.5) (2025-08-31)
- Add tasks endpoints to v2
- Add missing endpoints from collections to v2
- Add missing endpoints from query to v2
- Add SSO auth token implementation
- Add missing endpoints from foxx to v2
- Switch to Go 1.23.12

## [2.1.3](https://github.com/arangodb/go-driver/tree/v2.1.3) (2025-02-21)
- Switch to Go 1.22.11
- Switch to jwt-go v5
- Fix incorrect Http method for ReplaceDocuments
- Fix unmarshalling error due to field name collision in Documents.
- Add bulk operations on Collections to VertexCollection and Edges (General and Satellite Graphs only)
- Add OldRev to CollectionDocumentUpdateResponse and CollectionDocumentReplaceResponse


## [2.1.2](https://github.com/arangodb/go-driver/tree/v2.1.2) (2024-11-15)
- Expose `NewType` method
- Connection configuration helper
- Adjust Cursor options
- Switch to Go 1.22.8
- Remove deprecated context functions
- Fix Error Handler in CreateCollectionWithOptions

## [2.1.1](https://github.com/arangodb/go-driver/tree/v2.1.1) (2024-09-27)
- Improve backup tests stability
- CheckAvailability function for the specific member
- Switch to Go 1.22.6
- Support for missing dirty read options (query, transaction apis)
- Get inbound and outbound edges
- Deprecate VPACK support

## [2.1.0](https://github.com/arangodb/go-driver/tree/v2.1.0) (2024-04-02)
- Switch to Go 1.21.5
- Disable AF mode in tests (not supported since 3.12)
- Allow skipping validation for Database and Collection existence
- Add support for Graph API
- Add support for Graph API - Vertex
- Add support for Graph API - Edge
- Align ArangoSearchView and ArangoSearchAliasView with API
- `MDI` and `MDI-Prefixed` indexes. Deprecate `ZKD` index
- Fix url encoding for names with slashes
- Users API support
- Add ArangoDBConfiguration to Client config. Deprecate Context config options
- External versioning
- Switch to Go 1.21.8
- multi_delimiter analyzer support
- Wildcard analyzer support
- Backup API support
- Admin Cluster API support
- Set Licence API support
- Transparent compression of requests and responses (ArangoDBConfiguration.Compression)
- Fix Cursor batch


## [2.0.3](https://github.com/arangodb/go-driver/tree/v2.0.3) (2023-10-31)
- Add optional status code checks. Consistent return of response
- JavaScript Transactions API
- Async Client
- Fix connection.NewRequestWithEndpoint()
- Add support for MaglevHashEndpoints
- Add basic support for Views and Analyzers
- Add ServerMode/SetServerMode/ServerID
- Add collection Truncate, Count, Properties, SetProperties
- Add and re-organize missing collection properties fields
- Rename CreateCollectionOptions to CreateCollectionProperties
- Add support for missing query options (create documents, remove collection, remove view)
- Adjust CursorStats and JournalSize types
- Improve returning old doc handling in CollectionDocumentDelete
- Agency: Supply ClientID with agency transactions
- Automate release process

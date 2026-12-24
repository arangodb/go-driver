---
name: arangodb-go-driver-v2
description: >-
  Write Go application code that uses the ArangoDB Go driver v2
  (module github.com/arangodb/go-driver/v2, packages arangodb, connection,
  arangodb/shared) against ArangoDB 3.12. Use when a Go program must connect
  to ArangoDB (single server or cluster, TLS), authenticate with a password
  or JWT, create or open databases and collections, read
  or write documents and edges, import JSON data, run AQL queries with bind
  parameters, iterate cursors, create named graphs and run graph traversals,
  use stream transactions, or handle ArangoDB errors. Not for the deprecated
  v1 module (github.com/arangodb/go-driver) or for ArangoDB 4.0 (use
  github.com/arangodb/go-driver/v3).
license: Apache-2.0
metadata:
  module: github.com/arangodb/go-driver/v2
  server: ArangoDB 3.12
---

# ArangoDB Go driver v2

This skill ships inside the driver module, so it matches the driver version
you resolved. When you are unsure about an API, check it against this
version's source code rather than memory (see [Verify the API](#verify-the-api)).

## Choose the right module

| ArangoDB server | Go module | Import |
| --- | --- | --- |
| 3.12 | `github.com/arangodb/go-driver/v2` | `github.com/arangodb/go-driver/v2/arangodb` |
| 4.0 | `github.com/arangodb/go-driver/v3` | not this skill |
| any (deprecated) | `github.com/arangodb/go-driver` (v1) | do not use for new code |

```sh
go get github.com/arangodb/go-driver/v2@<version>
```

## Packages

- `github.com/arangodb/go-driver/v2/arangodb`: client, databases,
  collections, documents, queries, graphs, transactions.
- `github.com/arangodb/go-driver/v2/connection`: endpoints, HTTP/1.1 and
  HTTP/2 connections, authentication, retry wrappers.
- `github.com/arangodb/go-driver/v2/arangodb/shared`: error helpers
  (`IsNotFound`, `IsConflict`, `IsNoMoreDocuments`, ...).
- `github.com/arangodb/go-driver/v2/utils`: `utils.NewType(v)` returns `&v`,
  for the many optional pointer fields in option structs.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/arangodb/go-driver/v2/arangodb"
	"github.com/arangodb/go-driver/v2/connection"
)

func main() {
	ctx := context.Background()

	endpoint := connection.NewRoundRobinEndpoints([]string{"http://127.0.0.1:8529"})
	conn := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(endpoint, false))
	if err := conn.SetAuthentication(connection.NewBasicAuth("root", "password")); err != nil {
		log.Fatal(err)
	}
	client := arangodb.NewClient(conn)

	db, err := client.GetDatabase(ctx, "_system", nil)
	if err != nil {
		log.Fatal(err)
	}

	// Needs no collection, so it runs on a fresh server.
	cursor, err := db.Query(ctx, "FOR i IN 1..@n RETURN { n: i, square: i * i }", &arangodb.QueryOptions{
		BindVars: map[string]interface{}{"n": 3},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer cursor.Close()

	for cursor.HasMore() {
		var doc map[string]interface{}
		if _, err := cursor.ReadDocument(ctx, &doc); err != nil {
			log.Fatal(err)
		}
		fmt.Println(doc)
	}
}
```

## Rules that prevent most mistakes

1. Every call takes a `context.Context` as its first argument. Options go in
   typed option structs (`*arangodb.QueryOptions`, ...), and `nil` means
   defaults. v1-style context helpers such as `driver.WithWaitForSync` do
   not exist in v2.
2. Create collections with `db.CreateCollectionV2(ctx, name, props)`. For an
   edge collection, set
   `Type: utils.NewType(arangodb.CollectionTypeEdge)`. A plain document
   collection is the default.
3. Pass bind parameters in `QueryOptions.BindVars`. Use `@name` for values
   and `@@name` for collection names. Never format user input into AQL.
4. Always `defer cursor.Close()`. Loop with `for cursor.HasMore()` and
   `cursor.ReadDocument(ctx, &v)`. `v` can be a struct, a map, or a scalar
   (for `RETURN v._id`, read into a `string`).
5. Multi-document calls (`CreateDocuments`, `ReadDocuments`, ...) return a
   reader. Call `Read()` (or `Read(&doc)` for reads and deletes) until
   `shared.IsNoMoreDocuments(err)`. Any other error from `Read()` belongs to
   that one document only.
6. Check errors with the `shared` helpers, not by comparing strings:
   `shared.IsNotFound(err)` (404) and `shared.IsConflict(err)` (409, for
   example a duplicate key or a name that already exists).
7. Map struct fields with `json` tags: `_key`, `_id`, `_rev`, and
   `_from`/`_to` for edges. Use `omitempty` on `_key` to let the server
   generate keys.
8. A `GraphDefinition` with edge definitions creates any missing collections
   with the right types. Creating them first is fine. Graph traversals
   are plain AQL run through `db.Query`.
9. `DefaultHTTP2ConfigurationWrapper(endpoint, insecureSkipVerify)`: an
   `http://` endpoint uses cleartext HTTP/2 (h2c), `https://` uses TLS.
   For a server certificate from a private CA, keep `insecureSkipVerify`
   `false` and add the CA (an `*x509.CertPool` filled with
   `AppendCertsFromPEM`) to the config before creating the connection:

   ```go
   cfg := connection.DefaultHTTP2ConfigurationWrapper(ep, false) // HTTP/2
   cfg.Transport.TLSClientConfig.RootCAs = pool
   conn := connection.NewHttp2Connection(cfg)

   cfg1 := connection.DefaultHTTPConfigurationWrapper(ep, false) // HTTP/1.1
   cfg1.Transport.(*http.Transport).TLSClientConfig.RootCAs = pool
   conn1 := connection.NewHttpConnection(cfg1)
   ```

   Pass `true` only for self-signed test certificates. More in
   [references/connection.md](references/connection.md#tls-with-a-custom-ca).
10. To print query results as JSON, use `json.NewEncoder(os.Stdout)` with
    `SetEscapeHTML(false)`. By default, `encoding/json` escapes `<`, `>` and
    `&` as Unicode sequences; `SetEscapeHTML(false)` keeps them literal.
    With this setting, a traversal path such as `"Kerala -> Kochi"` retains
    its literal `>` character. `json.Marshal` and `json.MarshalIndent`
    always escape them and cannot turn this off.
11. Pick the authentication by what you have. All three are in the
    `connection` package; details are in
    [references/connection.md](references/connection.md#authentication).
    - Username and password: `conn.SetAuthentication(connection.NewBasicAuth(user, password))`.
    - JWT from username and password: `conn = connection.NewJWTAuthWrapper(user, password)(conn)`.
      It logs in on an authentication-layer `401` and retries the request once,
      including for `ReadDocuments` and `DeleteDocuments`. Token renewal and
      authentication access are synchronized for the built-in HTTP connections.
    - An existing JWT (for example from a file or a secret store):
      `conn.SetAuthentication(connection.NewHeaderAuth("Authorization", "bearer %s", token))`.
      It is never refreshed. `NewSSOAuthWrapper` is only for servers set up
      for single sign-on.
12. In a cluster, list every coordinator in `NewRoundRobinEndpoints` and wrap
    the connection with `connection.RetryOn503(conn, 5)`. Set
    `NumberOfShards`, `ReplicationFactor`
    (`utils.NewType(arangodb.ReplicationFactor(2))`), `WriteConcern` and
    `ShardKeys` in `CreateCollectionV2`, and read them back from
    `col.Properties(ctx)`. With `ShardKeys` other than `_key`, documents must
    not set their own `_key`. See
    [references/data.md](references/data.md#cluster-sharding-and-replication).
13. `client.Version(ctx)` returns an `arangodb.VersionInfo`. Its `Version`
    field has the type `arangodb.Version`, not `string`: use
    `string(info.Version)` to print it or store it in a `string` field.

## Common tasks

The rules above cover most programs. Open a reference file only when your
task needs more than the rules give, and only the row that matches it. For
example, JWT login needs only `connection.md`; do not read all four files.

| Task | Read |
| --- | --- |
| HTTP/1.1 vs HTTP/2, TLS with a custom CA, basic auth, JWT (login, existing token, refresh), clusters, retries, pooling | [references/connection.md](references/connection.md) |
| Databases, collections, sharding and replication, document CRUD, bulk create, import, errors | [references/data.md](references/data.md) |
| AQL queries, cursors, batches, named graphs, traversals, transactions | [references/queries-graphs-transactions.md](references/queries-graphs-transactions.md) |
| A complete program: load JSON, build a graph, traverse, print JSON | [references/example-graph-program.md](references/example-graph-program.md) |

## Verify the API

This version's source code is the source of truth. Find it from the user's
module, then read or search it:

```sh
go mod download github.com/arangodb/go-driver/v2
DRIVER_DIR=$(go list -m -f '{{.Dir}}' github.com/arangodb/go-driver/v2)
go doc github.com/arangodb/go-driver/v2/arangodb Database
go doc github.com/arangodb/go-driver/v2/arangodb QueryOptions
grep -rn "func NewHttp2Connection" "$DRIVER_DIR/connection"
```

- `$DRIVER_DIR/arangodb/*.go` holds the public interfaces. Method lists are
  in `database*.go`, `collection*.go`, `graph*.go`, and `cursor.go`.
- `$DRIVER_DIR/examples/` has runnable connection examples.
- `$DRIVER_DIR/tests/` has integration tests that exercise almost every API.
  Search there for real usage of a method.
- `$DRIVER_DIR/CHANGELOG.md` lists what changed per release.

If the code does not compile, read the exact interface in `$DRIVER_DIR`
before trying another name. Do not guess v1 names
(`driver.NewClient`, `http.NewConnection`, `db.CreateCollection`).

# Complete program: import data, create a graph, traverse (go-driver v2)

This program does the following:
- creates the vertex collections `people` and `companies`
- creates the edge collections `knows` (people to people) and `works_at`
  (people to companies)
- imports their documents from `network.json`
- creates the named graph `network`
- runs a traversal from `people/alice` with a bind parameter
- prints the result as a JSON array

It is safe to run more than once. Existing collections and the graph are
reused, and each collection is truncated before the import. Without the
truncate, edges without a `_key` would be inserted again on every run, and
the traversal would return duplicates.

Example `network.json`:

```json
{
  "people":    [{"_key": "alice", "name": "Alice"}, {"_key": "bob", "name": "Bob"}],
  "companies": [{"_key": "acme", "name": "Acme"}],
  "knows":     [{"_from": "people/alice", "_to": "people/bob"}],
  "works_at":  [{"_from": "people/alice", "_to": "companies/acme"}]
}
```

`main.go`:

```go
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"time"

	"github.com/arangodb/go-driver/v2/arangodb"
	"github.com/arangodb/go-driver/v2/arangodb/shared"
	"github.com/arangodb/go-driver/v2/connection"
	"github.com/arangodb/go-driver/v2/utils"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	// Connect.
	endpoint := connection.NewRoundRobinEndpoints([]string{"http://127.0.0.1:8529"})
	conn := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(endpoint, false))
	if err := conn.SetAuthentication(connection.NewBasicAuth("root", "test")); err != nil {
		log.Fatal(err)
	}
	client := arangodb.NewClient(conn)

	db, err := client.GetDatabase(ctx, "_system", nil)
	if err != nil {
		log.Fatal(err)
	}

	// Collections: vertices are document collections, edges need CollectionTypeEdge.
	collections := []struct {
		name string
		typ  arangodb.CollectionType
	}{
		{"people", arangodb.CollectionTypeDocument},
		{"companies", arangodb.CollectionTypeDocument},
		{"knows", arangodb.CollectionTypeEdge},
		{"works_at", arangodb.CollectionTypeEdge},
	}
	for _, c := range collections {
		if err := ensureCollection(ctx, db, c.name, c.typ); err != nil {
			log.Fatalf("collection %s: %v", c.name, err)
		}
	}

	// Import data: one JSON array per collection.
	raw, err := os.ReadFile("network.json")
	if err != nil {
		log.Fatal(err)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil {
		log.Fatal(err)
	}
	for _, c := range collections {
		docs, ok := data[c.name]
		if !ok {
			continue
		}
		col, err := db.GetCollection(ctx, c.name, nil)
		if err != nil {
			log.Fatal(err)
		}
		if err := col.Truncate(ctx); err != nil { // start from a clean state on every run
			log.Fatal(err)
		}
		res, err := col.ImportDocumentsWithOptions(ctx, string(docs), arangodb.ImportDocumentTypeArray,
			&arangodb.CollectionDocumentImportOptions{
				Complete: utils.NewType(true), // fail the whole import on any error
			})
		if err != nil {
			log.Fatalf("import %s: %v", c.name, err)
		}
		log.Printf("%s: created=%d errors=%d", c.name, res.Created, res.Errors)
	}

	// Named graph.
	def := arangodb.GraphDefinition{
		EdgeDefinitions: []arangodb.EdgeDefinition{
			{Collection: "knows", From: []string{"people"}, To: []string{"people"}},
			{Collection: "works_at", From: []string{"people"}, To: []string{"companies"}},
		},
	}
	if _, err := db.CreateGraph(ctx, "network", &def, nil); err != nil && !shared.IsConflict(err) {
		log.Fatalf("create graph: %v", err)
	}

	// Traversal.
	cursor, err := db.Query(ctx, `FOR v IN 1..1 OUTBOUND @start GRAPH "network"
    SORT v._id
    RETURN v._id`, &arangodb.QueryOptions{
		BindVars: map[string]interface{}{"start": "people/alice"},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer cursor.Close()

	ids := []string{}
	for cursor.HasMore() {
		var id string
		if _, err := cursor.ReadDocument(ctx, &id); err != nil {
			log.Fatal(err)
		}
		ids = append(ids, id)
	}

	// json.Encoder with SetEscapeHTML(false) keeps "<", ">" and "&" literal.
	// Encoding with HTML escaping enabled replaces them with Unicode sequences.
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(ids); err != nil { // prints ["companies/acme","people/bob"]
		log.Fatal(err)
	}
}

func ensureCollection(ctx context.Context, db arangodb.Database, name string, t arangodb.CollectionType) error {
	exists, err := db.CollectionExists(ctx, name)
	if err != nil || exists {
		return err
	}
	_, err = db.CreateCollectionV2(ctx, name, &arangodb.CreateCollectionPropertiesV2{Type: utils.NewType(t)})
	if shared.IsConflict(err) { // created concurrently
		return nil
	}
	return err
}
```

Run it:

```sh
go mod init example.com/network
go get github.com/arangodb/go-driver/v2@<version>
go run .
```

Notes:
- `log` writes to stderr, so stdout contains only the JSON array.
- This program expects the collection-to-array JSON object shown above.
  Importing newline-delimited documents requires changing the input-loading
  code and using `arangodb.ImportDocumentTypeDocuments` (see
  [data.md](data.md#bulk-import)).
- If the existing collection types might be wrong, check them with
  `col.Properties(ctx)` (the `Type` field) before creating the graph.

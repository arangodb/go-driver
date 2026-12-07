# Databases, collections, and documents (go-driver v2)

Imports used below:

```go
import (
	"github.com/arangodb/go-driver/v2/arangodb"
	"github.com/arangodb/go-driver/v2/arangodb/shared"
	"github.com/arangodb/go-driver/v2/utils"
)
```

Example document type:

```go
type User struct {
	Key  string `json:"_key,omitempty"` // omitempty: the server generates a key when empty
	Name string `json:"name"`
	Age  int    `json:"age"`
}
```

## Databases

```go
db, err := client.GetDatabase(ctx, "shop", nil) // returns a NotFound error if missing
if shared.IsNotFound(err) {
	db, err = client.CreateDatabase(ctx, "shop", nil)
}
if err != nil {
	return err
}
```

- Also available: `client.DatabaseExists(ctx, name)`, `client.Databases(ctx)`,
  `db.Remove(ctx)`.
- `_system` always exists. Creating or dropping databases needs a user
  with access to `_system` (for example `root`).

## Collections

```go
func getOrCreateCollection(ctx context.Context, db arangodb.Database, name string, t arangodb.CollectionType) (arangodb.Collection, error) {
	exists, err := db.CollectionExists(ctx, name)
	if err != nil {
		return nil, err
	}
	if exists {
		return db.GetCollection(ctx, name, nil)
	}
	return db.CreateCollectionV2(ctx, name, &arangodb.CreateCollectionPropertiesV2{
		Type: utils.NewType(t), // arangodb.CollectionTypeDocument or arangodb.CollectionTypeEdge
	})
}
```

- `CreateCollectionV2` returns a Conflict error (`shared.IsConflict`) if the
  name exists.
- Optional properties are pointers. Use `utils.NewType(...)`, for example
  `NumberOfShards: utils.NewType(3)` or `WaitForSync: utils.NewType(true)`.
- Other calls: `db.Collections(ctx)`, `col.Remove(ctx)`, `col.Truncate(ctx)`,
  `col.Count(ctx)`.

### Cluster: sharding and replication

These options only matter in a cluster. A single server accepts and ignores
them.

```go
col, err := db.CreateCollectionV2(ctx, "orders", &arangodb.CreateCollectionPropertiesV2{
	NumberOfShards:    utils.NewType(3),
	ReplicationFactor: utils.NewType(arangodb.ReplicationFactor(2)), // copies of each shard
	WriteConcern:      utils.NewType(2),                             // copies that must confirm a write
	ShardKeys:         utils.NewType([]string{"customer"}),          // default is _key
})
```

- `WriteConcern` must not be higher than `ReplicationFactor`
  (`shared.IsInvalidRequest(err)`), and `ReplicationFactor` must not be
  higher than the number of DB-Servers.
- With `ShardKeys` other than `_key`, the server generates every `_key`.
  Creating or importing documents with your own `_key` fails with
  `must not specify _key for this collection`. A single server accepts
  such documents, so this only shows up in a cluster. Keep the default
  shard key if your data has its own keys.
- Read the settings back with `col.Properties(ctx)`:

```go
p, err := col.Properties(ctx)
if err != nil {
	return err
}
// p.NumberOfShards (int), p.ReplicationFactor (arangodb.ReplicationFactor),
// p.WriteConcern (int), p.ShardKeys ([]string)
fmt.Println(p.NumberOfShards, int(p.ReplicationFactor), p.WriteConcern, p.ShardKeys)
```

- `col.Shards(ctx, true)` lists the shards and their servers.
- Defaults for all collections of a database:

```go
db, err := client.CreateDatabase(ctx, "shop", &arangodb.CreateDatabaseOptions{
	Options: arangodb.CreateDatabaseDefaultOptions{ReplicationFactor: 2, WriteConcern: 2},
})
```

## Single documents

```go
// Create
meta, err := users.CreateDocument(ctx, User{Key: "alice", Name: "Alice", Age: 30})
if shared.IsConflict(err) {
	// a document with this _key already exists
} else if err != nil {
	return err
}
fmt.Println(meta.Key, meta.ID, meta.Rev) // "alice", "users/alice", "_hX..."

// Create and get the stored document back (including generated _key)
var created User
_, err = users.CreateDocumentWithOptions(ctx, User{Name: "Bob", Age: 25},
	&arangodb.CollectionDocumentCreateOptions{NewObject: &created})

// Read
var u User
_, err = users.ReadDocument(ctx, "alice", &u) // shared.IsNotFound(err) if missing

// Update: merge only the given fields
_, err = users.UpdateDocument(ctx, "alice", map[string]interface{}{"age": 31})

// Replace: overwrite the whole document
_, err = users.ReplaceDocument(ctx, "alice", User{Name: "Alice A.", Age: 31})

// Delete
_, err = users.DeleteDocument(ctx, "dave")
```

Each method has a `...WithOptions` variant. Between them, the option
structs cover `WithWaitForSync`, `OverwriteMode` (create), `NewObject` and
`OldObject` (to receive the new or old version), `IfMatch` (update, replace,
delete revision checks), `Silent`, and more.
Run `go doc github.com/arangodb/go-driver/v2/arangodb CollectionDocumentCreateOptions`
to list them.

## Many documents

```go
reader, err := users.CreateDocuments(ctx, []User{{Key: "carol", Name: "Carol"}, {Key: "dave", Name: "Dave"}})
if err != nil {
	return err // the whole request failed
}
for {
	m, err := reader.Read()
	if shared.IsNoMoreDocuments(err) {
		break
	}
	if err != nil {
		log.Printf("document failed: %v", err) // only this document failed
		continue
	}
	fmt.Println("created", m.Key)
}
```

`CreateDocuments`, `UpdateDocuments`, and `ReplaceDocuments` return readers
with `Read()` and `ReadAll()` methods. `ReadAll()` returns the response slice
and a parallel error slice.

`ReadDocuments` and `DeleteDocuments` return readers whose methods require
a destination: `Read(&doc)` for one response or `ReadAll(&docs)` for all
remaining responses, where `docs` is a slice. For example:

```go
reader, err := users.ReadDocuments(ctx, []string{"carol", "dave"})
if err != nil {
	return err
}
var docs []User
responses, errs := reader.ReadAll(&docs)
for i, err := range errs {
	if err != nil {
		log.Printf("document failed: %v", err)
		continue
	}
	fmt.Println(responses[i].Key, docs[i].Name)
}
```

For `DeleteDocuments`, the destination receives only the metadata of each
removed document (`_key`, `_id`, `_rev`); other fields stay empty. `Read`
returns an `arangodb.CollectionDocumentDeleteResponse`, and `ReadAll` returns
a slice of those beside the error slice.

To get the removed documents themselves, use `DeleteDocumentsWithOptions`
with `OldObject` set to a pointer (a non-pointer value leaves `Old` nil). Each
response then carries its own copy in `Old`:

```go
reader, err := users.DeleteDocumentsWithOptions(ctx, []string{"carol", "dave"},
	&arangodb.CollectionDocumentDeleteOptions{OldObject: &User{}})
if err != nil {
	return err
}
for {
	var meta arangodb.DocumentMeta
	resp, err := reader.Read(&meta)
	if shared.IsNoMoreDocuments(err) {
		break
	}
	if err != nil {
		log.Printf("document failed: %v", err)
		continue
	}
	fmt.Println("removed", resp.Key, resp.Old.(*User).Name)
}
```

## Edges

Edge documents are normal documents in an edge collection, with `_from` and
`_to` set to document IDs (`"<collection>/<key>"`):

```go
type Edge struct {
	From string `json:"_from"`
	To   string `json:"_to"`
}
_, err = knows.CreateDocument(ctx, Edge{From: "people/alice", To: "people/bob"})
```

## Bulk import

`ImportDocuments` sends raw JSON in one request and is the fastest way to
load a file:

```go
data := `[{"_key":"erin","name":"Erin"},{"_key":"frank","name":"Frank"}]`
res, err := users.ImportDocuments(ctx, data, arangodb.ImportDocumentTypeArray)
if err != nil {
	return err
}
fmt.Println(res.Created, res.Errors)
```

Document types:
- `ImportDocumentTypeArray`: one JSON array.
- `ImportDocumentTypeDocuments`: one JSON object per line.
- `ImportDocumentTypeAuto`: let the server detect array or documents.
- `ImportDocumentTypeTabular`: the first line is the header array.

Options go in `ImportDocumentsWithOptions(ctx, data, docType, &arangodb.CollectionDocumentImportOptions{...})`:
- `Complete: utils.NewType(true)`: fail the whole import on any error.
- `Overwrite: utils.NewType(true)`: remove all documents of the collection
  before the import (like `col.Truncate(ctx)` first).
- `OnDuplicate`: what to do when a `_key` already exists
  (`arangodb.ImportOnDuplicateError`, `ImportOnDuplicateUpdate`,
  `ImportOnDuplicateReplace`, `ImportOnDuplicateIgnore`).

To import data you already decoded into Go values, use `CreateDocuments`
instead.

## Errors

| Check | Meaning |
| --- | --- |
| `shared.IsNotFound(err)` | 404: database, collection, graph, or document missing |
| `shared.IsConflict(err)` | 409: duplicate name or `_key`, unique index violation |
| `shared.IsUnauthorized(err)` / `shared.IsForbidden(err)` | 401 / 403 |
| `shared.IsPreconditionFailed(err)` | 412: revision (`IfMatch`) mismatch |
| `shared.IsNoMoreDocuments(err)` | end of a reader or cursor |
| `shared.IsArangoError(err)` | `(bool, shared.ArangoError)` with `Code`, `ErrorNum`, `ErrorMessage` |

```go
if ok, ae := shared.IsArangoError(err); ok {
	log.Printf("arango error %d/%d: %s", ae.Code, ae.ErrorNum, ae.ErrorMessage)
}
```

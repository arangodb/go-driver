# AQL queries, graphs, and transactions (go-driver v2)

## AQL queries

```go
cursor, err := db.Query(ctx, "FOR u IN users FILTER u.age >= @min SORT u.name RETURN u",
	&arangodb.QueryOptions{
		BindVars: map[string]interface{}{"min": 18},
		Count:    true, // makes cursor.Count() valid
	})
if err != nil {
	return err
}
defer cursor.Close()

for cursor.HasMore() {
	var u User
	if _, err := cursor.ReadDocument(ctx, &u); err != nil {
		return err
	}
	fmt.Println(u.Name)
}
```

- `opts` may be `nil` for a query without bind parameters.
- Bind collection names with `@@name` and `"@name": "users"` in `BindVars`.
- Read scalars and IDs into matching Go types:

```go
var n int
_, err = cursor.ReadDocument(ctx, &n) // for "RETURN LENGTH(users)"
```

- To collect all results into a slice, append inside the `HasMore` loop.
  Start with `ids := []string{}` (not `var ids []string`) if an empty result
  must print as `[]` and not `null` with `encoding/json`.

### Large results

`QueryBatch` reads whole batches. Process the initial batch before fetching
the next one:

```go
var batch []User
bc, err := db.QueryBatch(ctx, "FOR u IN users RETURN u", &arangodb.QueryOptions{BatchSize: 1000}, &batch)
if err != nil {
	return err
}
defer bc.Close()
for {
	// QueryBatch populates the first batch before returning.
	fmt.Println("batch of", len(batch))
	if !bc.HasMoreBatches() {
		break
	}
	batch = nil
	if err := bc.ReadNextBatch(ctx, &batch); err != nil {
		return err
	}
}
```

To enable `RetryReadBatch`, set
`Options: arangodb.QuerySubOptions{AllowRetry: true}` when creating the cursor.

For a streaming cursor (results are computed lazily, and `Count()` is not
available), set `Options: arangodb.QuerySubOptions{Stream: true}`.

### Other query calls

- `db.ValidateQuery(ctx, q)` parses the query without running it.
- `db.ExplainQuery(ctx, q, bindVars, nil)` returns the execution plan.
- `go doc github.com/arangodb/go-driver/v2/arangodb QuerySubOptions` lists
  `FullCount`, `Profile`, `MaxRuntime`, and the other options.

## Named graphs

```go
def := arangodb.GraphDefinition{
	EdgeDefinitions: []arangodb.EdgeDefinition{
		{Collection: "knows", From: []string{"people"}, To: []string{"people"}},
		{Collection: "works_at", From: []string{"people"}, To: []string{"companies"}},
	},
}
g, err := db.CreateGraph(ctx, "network", &def, nil)
if shared.IsConflict(err) { // graph already exists
	g, err = db.Graph(ctx, "network", nil)
}
if err != nil {
	return err
}
```

- `CreateGraph` creates missing vertex and edge collections with the right
  types. Existing collections must already have the right type (edge
  collections as `CollectionTypeEdge`).
- In a cluster, `NumberOfShards`, `ReplicationFactor`, and `WriteConcern`
  in the `GraphDefinition` apply to the collections that `CreateGraph`
  creates. `ReplicationFactor` has an unexported type, so assign a
  constant (`ReplicationFactor: 2`), not an `int` variable.
- Leave `GraphDefinition.Name` empty, because the name is the second
  argument.
- Other calls: `db.GraphExists`, `db.Graphs`, `g.Remove(ctx, &arangodb.RemoveGraphOptions{DropCollections: true})`,
  `g.CreateVertexCollection`, `g.CreateEdgeDefinition`.
- Insert vertices and edges with normal collection methods
  (`db.GetCollection(...).CreateDocument(...)`). See [data.md](data.md#edges).

### Traversals

Traversals are AQL. Pass the start vertex as a bind parameter:

```go
cursor, err := db.Query(ctx, `FOR v IN 1..1 OUTBOUND @start GRAPH "network" SORT v._id RETURN v._id`,
	&arangodb.QueryOptions{BindVars: map[string]interface{}{"start": "people/alice"}})
if err != nil {
	return err
}
defer cursor.Close()
ids := []string{}
for cursor.HasMore() {
	var id string
	if _, err := cursor.ReadDocument(ctx, &id); err != nil {
		return err
	}
	ids = append(ids, id)
}
enc := json.NewEncoder(os.Stdout)
enc.SetEscapeHTML(false)
if err := enc.Encode(ids); err != nil { // prints ["companies/acme","people/bob"]
	return err
}
```

To print results as JSON, use a `json.Encoder` with `SetEscapeHTML(false)`
as above. By default, `encoding/json` escapes `<`, `>` and `&` as Unicode
sequences. With `SetEscapeHTML(false)`, a traversal path such as
`"Kerala -> Kochi"` retains its literal `>` character. `json.Marshal` and
`json.MarshalIndent` always escape them and cannot turn this off. Use
`enc.SetIndent("", "  ")` for indented output.

If an edge points to a vertex that does not exist, the traversal returns
`null` for that vertex, which reads into a Go `string` as `""`. Insert the
vertices before or together with their edges.

## Stream transactions

Managed: the driver commits when the function returns `nil`, and aborts when
it returns an error or panics.

```go
err := db.WithTransaction(ctx, arangodb.TransactionCollections{Write: []string{"users"}}, nil, nil, nil,
	func(ctx context.Context, t arangodb.Transaction) error {
		col, err := t.GetCollection(ctx, "users", nil)
		if err != nil {
			return err
		}
		if _, err := col.CreateDocument(ctx, User{Key: "gina", Name: "Gina"}); err != nil {
			return err
		}
		cursor, err := t.Query(ctx, "FOR u IN users FILTER u._key == 'erin' REMOVE u IN users", nil)
		if err != nil {
			return err
		}
		return cursor.Close()
	})
```

Manual:

```go
t, err := db.BeginTransaction(ctx, arangodb.TransactionCollections{Write: []string{"users"}},
	&arangodb.BeginTransactionOptions{LockTimeout: 5})
if err != nil {
	return err
}
col, err := t.GetCollection(ctx, "users", nil)
if err != nil {
	_ = t.Abort(ctx, nil)
	return err
}
if _, err := col.CreateDocument(ctx, User{Name: "Hank"}); err != nil {
	_ = t.Abort(ctx, nil)
	return err
}
return t.Commit(ctx, nil)
```

- Run operations through the `Transaction` (`t.GetCollection`, `t.Query`).
  Collections from `db` are not part of the transaction.
- Declare every collection the transaction reads (`Read`) or writes
  (`Write`/`Exclusive`).
- JavaScript transactions (`TransactionJS`) are deprecated. Do not use them
  for new code.

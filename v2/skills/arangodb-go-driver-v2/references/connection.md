# Connections and authentication (go-driver v2)

All snippets use these imports, plus `context` and `log` as needed:

```go
import (
	"github.com/arangodb/go-driver/v2/arangodb"
	"github.com/arangodb/go-driver/v2/connection"
)
```

A client is built in three steps: endpoints, then a connection, then
`arangodb.NewClient(conn)`. Create the client once and share it. It is safe
for concurrent use.

## HTTP/2 (recommended)

```go
func newClient(endpoint, user, password string) (arangodb.Client, error) {
	ep := connection.NewRoundRobinEndpoints([]string{endpoint})
	conn := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(ep, false))
	if err := conn.SetAuthentication(connection.NewBasicAuth(user, password)); err != nil {
		return nil, err
	}
	return arangodb.NewClient(conn), nil
}
```

- `http://host:8529` uses cleartext HTTP/2 (h2c). `https://` uses TLS.
- The second argument of `DefaultHTTP2ConfigurationWrapper` is
  `insecureSkipVerify`. Keep it `false` in production. Use `true` only for
  self-signed test certificates.
- `DefaultHTTP2ConfigurationWrapper` panics on an invalid endpoint scheme.
  Use `http://` or `https://`, not ArangoDB's `tcp://` or `ssl://`.

## HTTP/1.1

```go
ep := connection.NewRoundRobinEndpoints([]string{"http://localhost:8529"})
conn := connection.NewHttpConnection(connection.DefaultHTTPConfigurationWrapper(ep, false))
_ = conn.SetAuthentication(connection.NewBasicAuth("root", "password"))
client := arangodb.NewClient(conn)
```

Both connection types implement the same `connection.Connection` interface,
so the rest of the code does not change.

## Cluster, JWT, retries

```go
ep := connection.NewRoundRobinEndpoints([]string{
	"https://coordinator-1:8529",
	"https://coordinator-2:8529",
})
conn := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(ep, true))
conn = connection.NewJWTAuthWrapper("root", "password")(conn) // fetches a JWT and refreshes it after a 401
conn = connection.RetryOn503(conn, 5)                         // retry on 503 Service Unavailable
client := arangodb.NewClient(conn)
```

- List coordinators only, never DB-Servers or Agents.
- `NewRoundRobinEndpoints` spreads requests across the endpoints. For sticky
  routing, use `connection.NewMaglevHashEndpoints`.
- Wrappers are `func(Connection) Connection`, so they compose by wrapping.
- To use a raw JWT you already have:
  `conn.SetAuthentication(connection.NewHeaderAuth("Authorization", "bearer %s", token))`.

## Connection pool

```go
ep := connection.NewRoundRobinEndpoints([]string{"http://localhost:8529"})
conn, err := connection.NewPool(4, func() (connection.Connection, error) {
	c := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(ep, false))
	return c, c.SetAuthentication(connection.NewBasicAuth("root", "password"))
})
if err != nil {
	return nil, err
}
client := arangodb.NewClient(conn)
```

## Timeouts and cancellation

Requests honor the `context`:

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
info, err := client.Version(ctx)
```

## Check the connection

```go
info, err := client.Version(ctx)
if err != nil {
	log.Fatalf("cannot reach ArangoDB: %v", err)
}
log.Printf("server %s (%s)", info.Version, info.License)
```

## Look up more

- `go doc github.com/arangodb/go-driver/v2/connection`
- `$(go list -m -f '{{.Dir}}' github.com/arangodb/go-driver/v2)/examples/`
  has async requests, Maglev hashing, round robin, and retry examples.

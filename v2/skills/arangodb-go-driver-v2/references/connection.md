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
for concurrent use, except while a JWT wrapper renews its token (see
[Changing authentication](#changing-authentication)).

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

## TLS with a custom CA

For `https://` endpoints, the server certificate is checked against the
system CA store. If the server uses a certificate from your own CA, add that
CA to the transport that `Default*ConfigurationWrapper` creates:

```go
import (
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
)

func caPool(path string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(path) // PEM file of the CA certificate
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("no certificates in %s", path)
	}
	return pool, nil
}

ep := connection.NewRoundRobinEndpoints([]string{"https://db.example.com:8529"})

// HTTP/2
cfg := connection.DefaultHTTP2ConfigurationWrapper(ep, false)
cfg.Transport.TLSClientConfig.RootCAs = pool
conn := connection.NewHttp2Connection(cfg)

// HTTP/1.1
cfg1 := connection.DefaultHTTPConfigurationWrapper(ep, false)
cfg1.Transport.(*http.Transport).TLSClientConfig.RootCAs = pool
conn1 := connection.NewHttpConnection(cfg1)
```

- Set `RootCAs` on the config before calling `NewHttp2Connection` /
  `NewHttpConnection`. Keep `insecureSkipVerify` `false`.
- The host name in the endpoint must match the certificate (its subject
  alternative names). Otherwise the error is
  `x509: certificate is valid for ..., not ...`.
- Without the CA, requests fail with
  `x509: certificate signed by unknown authority`. Do not "fix" this with
  `insecureSkipVerify = true` outside of tests.
- For client certificates (mutual TLS), set
  `TLSClientConfig.Certificates` the same way.

## Authentication

### Username and password

`connection.NewBasicAuth(user, password)` sends the credentials with every
request (see the examples above).

### JWT from username and password (refreshed automatically)

```go
conn := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(ep, false))
conn = connection.NewJWTAuthWrapper("root", "password")(conn)
client := arangodb.NewClient(conn)
```

- The wrapper logs in through `POST /_open/auth` when a request gets
  `401 Unauthorized`, stores the token, and repeats the request. This
  happens on the first request and again whenever the token expires, so
  long-running programs keep working.
- Exception: `ReadDocuments` and `DeleteDocuments` (many documents at once)
  do not trigger the login. If one of them is the first request, or runs
  right after the token expired, it fails and `shared.IsUnauthorized(err)` is
  true. Make any other call first (for example `client.Version(ctx)`), and on
  that error make one other call and retry.
- Do not call `SetAuthentication` on the wrapped connection. It returns an
  error.
- A wrong password returns an error for which
  `connection.IsCodeError(err, 401)` is true.

### An existing JWT

```go
conn := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(ep, false))
if err := conn.SetAuthentication(connection.NewHeaderAuth("Authorization", "bearer %s", token)); err != nil {
	return nil, err
}
```

- The token is used as is and is never refreshed. After it expires, every
  request fails and `shared.IsUnauthorized(err)` is true.
- A superuser token signed with the server's JWT secret is used the same
  way. The driver does not create or sign tokens.
- To refresh a token from your own source (a secret store, an identity
  provider), use `WrapAuthentication`. The function runs on the first
  `401` and on every later `401`, with the same exception for
  `ReadDocuments` and `DeleteDocuments` as the JWT wrapper:

```go
conn = connection.WrapAuthentication(func(ctx context.Context, c connection.Connection) (connection.Authentication, error) {
	token, err := fetchToken(ctx) // your code
	if err != nil {
		return nil, err
	}
	return connection.NewHeaderAuth("Authorization", "bearer %s", token), nil
})(conn)
```

### Changing authentication

Changing the authentication of a connection is not synchronized with
requests that are running at the same time. This covers `SetAuthentication`
and the token renewal done by `NewJWTAuthWrapper` and `WrapAuthentication`.

- Set basic auth or an existing JWT once, before sharing the connection.
- If several goroutines share a connection with `NewJWTAuthWrapper` or
  `WrapAuthentication`, a renewal can race with their requests. Run requests
  on that connection one at a time, or give each goroutine its own
  connection.

## Cluster

```go
ep := connection.NewRoundRobinEndpoints([]string{
	"https://coordinator-1:8529",
	"https://coordinator-2:8529",
	"https://coordinator-3:8529",
})
conn := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(ep, false))
conn = connection.NewJWTAuthWrapper("root", "password")(conn)
conn = connection.RetryOn503(conn, 5) // retry on 503 Service Unavailable
client := arangodb.NewClient(conn)
```

- List coordinators only, never DB-Servers or Agents.
- `NewRoundRobinEndpoints` spreads requests across the coordinators. For
  sticky routing, use `connection.NewMaglevHashEndpoints`.
- Wrappers are `func(Connection) Connection`, so they compose by wrapping.
- The application code is the same as for a single server. Sharding and
  replication are options on databases, collections, and graphs. See
  [data.md](data.md#cluster-sharding-and-replication).
- `client.ServerRole(ctx)` returns `arangodb.ServerRoleCoordinator` in a
  cluster. `client.Health(ctx)` lists all servers and their status.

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

//
// DISCLAIMER
//
// Copyright 2026 ArangoDB GmbH, Cologne, Germany
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// Copyright holder is ArangoDB GmbH, Cologne, Germany
//

package connection

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"github.com/arangodb/go-driver/v3/arangodb/shared"
)

// jwtTestServer accepts only the most recently issued token. Other requests get
// 401 Unauthorized with the error body of the ArangoDB authentication layer. A PUT echoes the number of keys
// in its JSON array body, like a bulk read of documents.
type jwtTestServer struct {
	mu        sync.Mutex
	authCalls int
	accepted  string
	// failLogin makes /_open/auth answer 500 Internal Server Error.
	failLogin bool
	// loginEntered and loginRelease, when set, hold the next login until
	// loginRelease is closed. That login then fails.
	loginEntered chan struct{}
	loginRelease chan struct{}
	// rejected receives the path of each request rejected with 401, if set.
	rejected chan string
	// protoMajor is the HTTP major version of the last request.
	protoMajor int
	srv        *httptest.Server
}

func newJWTTestServer(t *testing.T) *jwtTestServer {
	s := &jwtTestServer{}
	// h2c serves HTTP/2 without TLS and still answers HTTP/1.1.
	s.srv = httptest.NewServer(h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		s.mu.Lock()
		s.protoMajor = r.ProtoMajor
		s.mu.Unlock()
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/_open/auth") {
			s.mu.Lock()
			if entered, release := s.loginEntered, s.loginRelease; entered != nil {
				s.loginEntered, s.loginRelease = nil, nil
				s.mu.Unlock()
				close(entered)
				<-release
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":true,"errorMessage":"login failed","code":500,"errorNum":4}`))
				return
			}
			if s.failLogin {
				s.mu.Unlock()
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":true,"errorMessage":"login failed","code":500,"errorNum":4}`))
				return
			}
			s.authCalls++
			s.accepted = fakeJWT(fmt.Sprintf("tok-%d", s.authCalls), time.Now().Add(time.Hour))
			token := s.accepted
			s.mu.Unlock()
			require.NoError(t, json.NewEncoder(w).Encode(map[string]string{"jwt": token}))
			return
		}

		s.mu.Lock()
		want, rejected := s.accepted, s.rejected
		s.mu.Unlock()
		if want == "" || r.Header.Get("Authorization") != "bearer "+want {
			if rejected != nil {
				rejected <- r.URL.Path
			}
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"error":true,"errorMessage":"User not authenticated","errorNum":11}`))
			return
		}

		if r.Method == http.MethodPut && r.URL.Path == "/_api/job/42" {
			_, _ = w.Write([]byte(`{"count":42}`))
			return
		}

		if r.Header.Get(ArangoHeaderAsyncKey) == ArangoHeaderAsyncValue {
			w.Header().Set(ArangoHeaderAsyncIDKey, "42")
			w.WriteHeader(http.StatusAccepted)
			return
		}

		var keys []string
		if r.Method == http.MethodPut {
			if err := json.NewDecoder(r.Body).Decode(&keys); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		require.NoError(t, json.NewEncoder(w).Encode(map[string]int{"count": len(keys)}))
	}), &http2.Server{}))
	t.Cleanup(s.srv.Close)
	return s
}

// rotate makes the server reject the current token, as after token expiry or a
// JWT secret reload.
func (s *jwtTestServer) rotate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accepted = "rejects-every-issued-token"
}

func (s *jwtTestServer) logins() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authCalls
}

func (s *jwtTestServer) connection() Connection {
	return NewJWTAuthWrapper("root", "passwd")(NewHttpConnection(HttpConfiguration{
		Endpoint:    NewRoundRobinEndpoints([]string{s.srv.URL}),
		ContentType: ApplicationJSON,
	}))
}

func (s *jwtTestServer) connectionHTTP2() Connection {
	// The default configuration allows HTTP/2 without TLS (h2c).
	config := DefaultHTTP2ConfigurationWrapper(NewRoundRobinEndpoints([]string{s.srv.URL}), false)
	config.ContentType = ApplicationJSON
	return NewJWTAuthWrapper("root", "passwd")(NewHttp2Connection(config))
}

func (s *jwtTestServer) lastProtoMajor() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.protoMajor
}

type countResponse struct {
	Count int `json:"count"`
}

// bulkRead sends a PUT with a body and allows only 200, as ReadDocuments and
// DeleteDocuments do. The connection turns any other status into an error.
func bulkRead(ctx context.Context, conn Connection, keys []string) (Response, countResponse, error) {
	var out countResponse
	resp, err := CallWithChecks(ctx, conn, http.MethodPut, NewUrl("_api", "document", "users"), &out,
		[]int{http.StatusOK}, WithBody(keys))
	return resp, out, err
}

func TestWrapAuthentication_LogsInWhenAllowedStatusCodesTurn401IntoError(t *testing.T) {
	s := newJWTTestServer(t)
	conn := s.connection()
	ctx := context.Background()

	// First request on the connection: no token yet.
	resp, out, err := bulkRead(ctx, conn, []string{"alice", "bob"})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.Code())
	require.Equal(t, 2, out.Count, "the repeated request must send the body again")
	require.Equal(t, 1, s.logins())

	// The token is no longer accepted.
	s.rotate()
	resp, out, err = bulkRead(ctx, conn, []string{"alice", "bob", "carol"})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.Code())
	require.Equal(t, 3, out.Count)
	require.Equal(t, 2, s.logins())
}

func TestWrapAuthentication_RetriesOnlyOnce(t *testing.T) {
	var logins int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/_open/auth") {
			logins++
			_, _ = w.Write([]byte(`{"jwt":"never-accepted"}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":401,"error":true,"errorMessage":"User not authenticated","errorNum":11}`))
	}))
	defer srv.Close()

	conn := NewJWTAuthWrapper("root", "passwd")(NewHttpConnection(HttpConfiguration{
		Endpoint:    NewRoundRobinEndpoints([]string{srv.URL}),
		ContentType: ApplicationJSON,
	}))

	_, _, err := bulkRead(context.Background(), conn, []string{"alice"})
	require.Error(t, err)
	require.Equal(t, 1, logins, "a request must log in and repeat at most once")
}

func TestWrapAuthentication_NetworkErrorDoesNotLogIn(t *testing.T) {
	s := newJWTTestServer(t)
	conn := s.connection()
	s.srv.Close()

	require.NotPanics(t, func() {
		_, _, err := bulkRead(context.Background(), conn, []string{"alice"})
		require.Error(t, err)
	})
	require.Equal(t, 0, s.logins())
}

type unauthorizedInput struct {
	err error
}

func (i unauthorizedInput) MarshalJSON() ([]byte, error) { return nil, i.err }

func (i unauthorizedInput) RequestModifier(Request) error { return i.err }

func TestWrapAuthentication_PreSendUnauthorizedErrorDoesNotLogIn(t *testing.T) {
	// HTTP/2 streams the body, so its MarshalJSON errors occur during sending.
	for _, tc := range []struct {
		useHTTP2 bool
		source   string
	}{
		{false, "MarshalJSON"},
		{false, "RequestModifier"},
		{true, "RequestModifier"},
	} {
		useHTTP2, source := tc.useHTTP2, tc.source
		t.Run(fmt.Sprintf("HTTP2=%t/%s", useHTTP2, source), func(t *testing.T) {
			var mu sync.Mutex
			var requests int
			srv := httptest.NewServer(h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				requests++
				mu.Unlock()
				w.WriteHeader(http.StatusInternalServerError)
			}), &http2.Server{}))
			t.Cleanup(srv.Close)
			endpoint := NewRoundRobinEndpoints([]string{srv.URL})
			var base Connection
			if useHTTP2 {
				config := DefaultHTTP2ConfigurationWrapper(endpoint, false)
				config.ContentType = ApplicationJSON
				base = NewHttp2Connection(config)
			} else {
				base = NewHttpConnection(HttpConfiguration{Endpoint: endpoint, ContentType: ApplicationJSON})
			}
			original := shared.ArangoError{HasError: true, Code: http.StatusUnauthorized, ErrorMessage: "pre-send 401"}
			var input interface{}
			if source == "MarshalJSON" {
				input = unauthorizedInput{err: original}
			} else {
				require.NoError(t, base.SetAuthentication(unauthorizedInput{err: original}))
			}
			var logins int
			conn := WrapAuthentication(func(context.Context, Connection) (Authentication, error) {
				logins++
				return nil, original
			})(base)
			require.NotPanics(t, func() {
				_, err := CallWithChecks(context.Background(), conn, http.MethodPost, NewUrl("_api", "document", "users"), nil,
					[]int{http.StatusCreated}, WithBody(input))
				require.ErrorIs(t, err, original, "the original pre-send error must reach the caller")
			})
			require.Zero(t, logins, "a local error must not trigger authentication")
			mu.Lock()
			defer mu.Unlock()
			require.Zero(t, requests, "a local error must not send any request")
		})
	}
}

func TestWrapAuthentication_ConcurrentRequestsShareOneLogin(t *testing.T) {
	s := newJWTTestServer(t)
	conn := s.connection()
	ctx := context.Background()

	run := func() {
		var wg sync.WaitGroup
		errs := make(chan error, 20)
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var out countResponse
				if i%2 == 0 {
					_, _, err := bulkRead(ctx, conn, []string{"alice"})
					errs <- err
					return
				}
				_, err := CallGet(ctx, conn, NewUrl("_api", "version"), &out)
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}
	}

	// All requests start without a token.
	run()
	require.Equal(t, 1, s.logins(), "requests that got 401 together must share one login")

	// All requests use a token the server no longer accepts.
	s.rotate()
	run()
	require.Equal(t, 2, s.logins(), "requests that got 401 together must share one login")
}

// pauseConnection holds back the first bulk read until release is closed, so a
// test can log in on another request between the start of the bulk read and
// the moment its token is chosen.
type pauseConnection struct {
	Connection
	paused  chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *pauseConnection) Do(ctx context.Context, request Request, output interface{}, allowedStatusCodes ...int) (Response, error) {
	if strings.Contains(request.URL(), "_api/document") {
		p.once.Do(func() {
			close(p.paused)
			<-p.release
		})
	}
	return p.Connection.Do(ctx, request, output, allowedStatusCodes...)
}

func TestWrapAuthentication_LogsInWhenTokenFromNewerLoginIsRejected(t *testing.T) {
	s := newJWTTestServer(t)
	pause := &pauseConnection{
		Connection: NewHttpConnection(HttpConfiguration{
			Endpoint:    NewRoundRobinEndpoints([]string{s.srv.URL}),
			ContentType: ApplicationJSON,
		}),
		paused:  make(chan struct{}),
		release: make(chan struct{}),
	}
	conn := NewJWTAuthWrapper("root", "passwd")(pause)
	ctx := context.Background()
	var out countResponse

	_, err := CallGet(ctx, conn, NewUrl("_api", "version"), &out)
	require.NoError(t, err)
	require.Equal(t, 1, s.logins())

	// Request A starts, then waits before its token is chosen.
	done := make(chan error, 1)
	go func() {
		_, _, err := bulkRead(ctx, conn, []string{"alice"})
		done <- err
	}()
	<-pause.paused

	// Request B logs in with a new token while A waits.
	s.rotate()
	_, err = CallGet(ctx, conn, NewUrl("_api", "version"), &out)
	require.NoError(t, err)
	require.Equal(t, 2, s.logins())

	// The server rejects the new token too. A sends it, gets 401 and must log in
	// itself, because no login has happened since A's token was chosen.
	s.rotate()
	close(pause.release)
	require.NoError(t, <-done)
	require.Equal(t, 3, s.logins())
}

func (s *jwtTestServer) setFailLogin(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failLogin = fail
}

func TestWrapAuthentication_LogsInAgainAfterFailedLogin(t *testing.T) {
	s := newJWTTestServer(t)
	conn := s.connection()
	ctx := context.Background()

	_, _, err := bulkRead(ctx, conn, []string{"alice"})
	require.NoError(t, err)
	require.Equal(t, 1, s.logins())

	// The token expires and the next login fails.
	s.rotate()
	s.setFailLogin(true)
	_, _, err = bulkRead(ctx, conn, []string{"alice"})
	require.Error(t, err)

	// Login works again: the next request must log in, not keep failing.
	s.setFailLogin(false)
	_, out, err := bulkRead(ctx, conn, []string{"alice", "bob"})
	require.NoError(t, err)
	require.Equal(t, 2, out.Count)
	require.Equal(t, 2, s.logins())
}

func TestWrapAuthentication_RequestSentDuringFailedLoginLogsIn(t *testing.T) {
	s := newJWTTestServer(t)
	conn := s.connection()
	ctx := context.Background()

	_, _, err := bulkRead(ctx, conn, []string{"alice"})
	require.NoError(t, err)
	require.Equal(t, 1, s.logins())

	// The token expires. The next login waits, then fails.
	entered, release := make(chan struct{}), make(chan struct{})
	rejected := make(chan string, 10)
	s.mu.Lock()
	s.accepted = "rejects-every-issued-token"
	s.loginEntered, s.loginRelease, s.rejected = entered, release, rejected
	s.mu.Unlock()

	failed := make(chan error, 1)
	go func() {
		_, _, err := bulkRead(ctx, conn, []string{"alice"})
		failed <- err
	}()
	<-entered

	// Request C is sent while that login runs, so it carries no token.
	done := make(chan error, 1)
	go func() {
		var out countResponse
		_, err := CallWithChecks(ctx, conn, http.MethodGet, NewUrl("_api", "version"), &out, []int{http.StatusOK})
		done <- err
	}()
	for path := range rejected {
		if strings.HasSuffix(path, "/_api/version") {
			break
		}
	}

	close(release)
	require.Error(t, <-failed)
	// Logins work again, so C must log in itself instead of retrying a
	// rejected token.
	require.NoError(t, <-done)
	require.Equal(t, 2, s.logins())
}

// valueRequest is a custom Request implemented as a value type with a slice,
// so it cannot be used as a map key.
type valueRequest struct {
	Request
	tags []string
}

// baseResponse lets codeResponse embed Response without the field name
// hiding the Response method.
type baseResponse = Response

type codeResponse struct {
	baseResponse
	code int
}

func (r codeResponse) Code() int { return r.code }

func (r codeResponse) Header(string) string { return "" }

type noopAuth struct{}

func (noopAuth) RequestModifier(Request) error { return nil }

// customConnection answers with the codes in order and applies its
// authentication to each request, as a custom Connection would.
type customConnection struct {
	Connection
	mu    sync.Mutex
	auth  Authentication
	codes []int
}

func (c *customConnection) GetAuthentication() Authentication {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.auth
}

func (c *customConnection) SetAuthentication(a Authentication) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.auth = a
	return nil
}

func (c *customConnection) Do(_ context.Context, request Request, _ interface{}, _ ...int) (Response, error) {
	if a := c.GetAuthentication(); a != nil {
		if err := a.RequestModifier(request); err != nil {
			return nil, err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	code := c.codes[0]
	if len(c.codes) > 1 {
		c.codes = c.codes[1:]
	}
	return codeResponse{code: code}, nil
}

func TestWrapAuthentication_CustomRequestValueType(t *testing.T) {
	logins := 0
	getter := func(context.Context, Connection) (Authentication, error) {
		logins++
		return noopAuth{}, nil
	}
	inner := &customConnection{codes: []int{http.StatusOK}}
	conn := WrapAuthentication(getter)(inner)
	req := valueRequest{tags: []string{"a"}}

	require.NotPanics(t, func() {
		resp, err := conn.Do(context.Background(), req, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.Code())
	})

	// A 401 logs in and repeats the request; the token is then applied to a
	// value-type request.
	inner.codes = []int{http.StatusUnauthorized, http.StatusOK, http.StatusUnauthorized, http.StatusOK}
	for i := 1; i <= 2; i++ {
		require.NotPanics(t, func() {
			resp, err := conn.Do(context.Background(), req, nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.Code())
		})
		require.Equal(t, i, logins)
	}
}

func TestWrapAuthentication_HTTP2(t *testing.T) {
	s := newJWTTestServer(t)
	conn := s.connectionHTTP2()
	ctx := context.Background()

	_, out, err := bulkRead(ctx, conn, []string{"alice", "bob"})
	require.NoError(t, err)
	require.Equal(t, 2, out.Count)
	require.Equal(t, 2, s.lastProtoMajor(), "the request must use HTTP/2")
	require.Equal(t, 1, s.logins())

	s.rotate()
	_, out, err = bulkRead(ctx, conn, []string{"alice", "bob", "carol"})
	require.NoError(t, err)
	require.Equal(t, 3, out.Count)
	require.Equal(t, 2, s.lastProtoMajor())
	require.Equal(t, 2, s.logins())
}

func TestWrapAuthentication_Stream(t *testing.T) {
	for name, connect := range map[string]func(*jwtTestServer) Connection{
		"HTTP/1.1": (*jwtTestServer).connection,
		"HTTP/2":   (*jwtTestServer).connectionHTTP2,
	} {
		t.Run(name, func(t *testing.T) {
			s := newJWTTestServer(t)
			conn := connect(s)
			ctx := context.Background()

			stream := func(keys []string) int {
				resp, body, err := CallStream(ctx, conn, http.MethodPut, NewUrl("_api", "document", "users"), WithBody(keys))
				require.NoError(t, err)
				defer body.Close()
				require.Equal(t, http.StatusOK, resp.Code())
				var out countResponse
				require.NoError(t, json.NewDecoder(body).Decode(&out))
				return out.Count
			}

			// First request: no token yet.
			require.Equal(t, 2, stream([]string{"alice", "bob"}), "the repeated request must send the body again")
			require.Equal(t, 1, s.logins())

			// The token is no longer accepted.
			s.rotate()
			require.Equal(t, 1, stream([]string{"alice"}))
			require.Equal(t, 2, s.logins())
		})
	}
}

// snapshotConnection installs authentication just after returning the old value,
// modeling a login that completes between successive reads.
type snapshotConnection struct {
	Connection
	auth  Authentication
	next  Authentication
	reads int
}

func (c *snapshotConnection) GetAuthentication() Authentication {
	c.reads++
	auth := c.auth
	c.auth = c.next
	return auth
}

func TestWrapAuthentication_GetAuthenticationSnapshot(t *testing.T) {
	auth := NewHeaderAuth("Authorization", "bearer token")
	inner := &snapshotConnection{next: &loginAuth{Authentication: auth}}
	conn := WrapAuthentication(nil)(inner)
	require.Nil(t, conn.GetAuthentication())
	require.Equal(t, 1, inner.reads)
	require.Equal(t, auth, conn.GetAuthentication())
}

func TestWrapAuthentication_AsyncRequestReplacement(t *testing.T) {
	for _, useHTTP2 := range []bool{false, true} {
		t.Run(fmt.Sprintf("HTTP2=%t", useHTTP2), func(t *testing.T) {
			s := newJWTTestServer(t)
			var base Connection
			endpoint := NewRoundRobinEndpoints([]string{s.srv.URL})
			if useHTTP2 {
				config := DefaultHTTP2ConfigurationWrapper(endpoint, false)
				config.ContentType = ApplicationJSON
				base = NewHttp2Connection(config)
			} else {
				base = NewHttpConnection(HttpConfiguration{Endpoint: endpoint, ContentType: ApplicationJSON})
			}
			// Supply tokens directly so this test isolates polling request replacement.
			conn := WrapAuthentication(func(context.Context, Connection) (Authentication, error) {
				s.mu.Lock()
				defer s.mu.Unlock()
				s.authCalls++
				s.accepted = fmt.Sprintf("token-%d", s.authCalls)
				return NewHeaderAuth("Authorization", "bearer %s", s.accepted), nil
			})(NewConnectionAsyncWrapper(base))
			ctx := WithAsyncID(context.Background(), "42")
			for i := 1; i <= 3; i++ {
				s.rotate()
				var out countResponse
				resp, err := CallWithChecks(ctx, conn, http.MethodGet, NewUrl("_api", "version"), &out, []int{http.StatusOK})
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.Code())
				require.Equal(t, 42, out.Count)
				require.Equal(t, i, s.logins())
			}

			// Calls sharing a caller context must track their own token snapshot.
			s.rotate()
			var wg sync.WaitGroup
			errs := make(chan error, 20)
			for i := 0; i < cap(errs); i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					var out countResponse
					_, err := CallWithChecks(ctx, conn, http.MethodGet, NewUrl("_api", "version"), &out, []int{http.StatusOK})
					errs <- err
				}()
			}
			wg.Wait()
			close(errs)
			for err := range errs {
				require.NoError(t, err)
			}
			require.Equal(t, 4, s.logins())
		})
	}
}

func TestWrapAuthentication_CustomConnectionUnknownGeneration(t *testing.T) {
	inner := &customConnection{codes: []int{http.StatusUnauthorized, http.StatusOK, http.StatusUnauthorized, http.StatusOK}}
	logins := 0
	conn := WrapAuthentication(func(context.Context, Connection) (Authentication, error) {
		logins++
		return noopAuth{}, nil
	})(inner)
	// A custom connection need not participate in the HTTP transport's tracking,
	// even when its request is a pointer. Unknown must not mean unauthenticated.
	req := &valueRequest{}
	for i := 1; i <= 2; i++ {
		resp, err := conn.Do(context.Background(), req, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.Code())
		require.Equal(t, i, logins)
	}
}

// unauthorizedOutput fails to decode with an ArangoError that has code 401,
// as a custom UnmarshalJSON may do with a successful response.
type unauthorizedOutput struct{}

func (*unauthorizedOutput) UnmarshalJSON([]byte) error {
	return shared.ArangoError{HasError: true, Code: http.StatusUnauthorized, ErrorNum: 11, ErrorMessage: "decoded 401"}
}

func TestWrapAuthentication_DecodeErrorOnSuccessDoesNotRepeat(t *testing.T) {
	for _, useHTTP2 := range []bool{false, true} {
		for _, wrapper := range []string{"direct", "retry", "async"} {
			t.Run(fmt.Sprintf("HTTP2=%t/%s", useHTTP2, wrapper), func(t *testing.T) {
				var mu sync.Mutex
				var logins, requests int
				var method, path string
				srv := httptest.NewServer(h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					mu.Lock()
					defer mu.Unlock()
					if strings.HasSuffix(r.URL.Path, "/_open/auth") {
						logins++
						_, _ = w.Write([]byte(`{"jwt":"token"}`))
						return
					}
					requests++
					method, path = r.Method, r.URL.Path
					if wrapper == "async" && requests > 1 {
						w.WriteHeader(http.StatusNotFound)
						_, _ = w.Write([]byte(`{"error":true,"code":404,"errorMessage":"job result already consumed"}`))
						return
					}
					_, _ = w.Write([]byte(`{"count":1}`))
				}), &http2.Server{}))
				t.Cleanup(srv.Close)
				endpoint := NewRoundRobinEndpoints([]string{srv.URL})
				var base Connection
				if useHTTP2 {
					config := DefaultHTTP2ConfigurationWrapper(endpoint, false)
					config.ContentType = ApplicationJSON
					base = NewHttp2Connection(config)
				} else {
					base = NewHttpConnection(HttpConfiguration{Endpoint: endpoint, ContentType: ApplicationJSON})
				}
				ctx := context.Background()
				switch wrapper {
				case "retry":
					base = RetryOn503(base, 2)
				case "async":
					base = NewConnectionAsyncWrapper(base)
					ctx = WithAsyncID(ctx, "42")
				}
				conn := NewJWTAuthWrapper("root", "passwd")(base)

				var out unauthorizedOutput
				resp, err := CallWithChecks(ctx, conn, http.MethodPost, NewUrl("_api", "document", "users"), &out,
					[]int{http.StatusOK}, WithBody(map[string]string{"_key": "alice"}))
				require.Error(t, err)
				require.True(t, shared.IsUnauthorized(err), "the decoding error must reach the caller")
				mu.Lock()
				defer mu.Unlock()
				require.Equal(t, 1, requests, "a successful request must not be repeated")
				if wrapper == "async" {
					require.Equal(t, http.MethodPut, method)
					require.Equal(t, "/_api/job/42", path)
				}
				require.Equal(t, 0, logins)
				require.NotNil(t, resp)
				require.Equal(t, http.StatusOK, resp.Code())
			})
		}
	}
}

func TestWrapAuthentication_AsyncLoginIsNotAsync(t *testing.T) {
	for _, useHTTP2 := range []bool{false, true} {
		t.Run(fmt.Sprintf("HTTP2=%t", useHTTP2), func(t *testing.T) {
			s := newJWTTestServer(t)
			endpoint := NewRoundRobinEndpoints([]string{s.srv.URL})
			var base Connection
			if useHTTP2 {
				config := DefaultHTTP2ConfigurationWrapper(endpoint, false)
				config.ContentType = ApplicationJSON
				base = NewHttp2Connection(config)
			} else {
				base = NewHttpConnection(HttpConfiguration{Endpoint: endpoint, ContentType: ApplicationJSON})
			}
			// The real JWT getter: its POST /_open/auth goes through the async wrapper.
			conn := NewJWTAuthWrapper("root", "passwd")(NewConnectionAsyncWrapper(base))

			// Polling a job: the login must stay a POST to /_open/auth.
			pollCtx := WithAsyncID(context.Background(), "42")
			for i := 1; i <= 2; i++ {
				s.rotate()
				var out countResponse
				resp, err := CallWithChecks(pollCtx, conn, http.MethodGet, NewUrl("_api", "version"), &out, []int{http.StatusOK})
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.Code())
				require.Equal(t, 42, out.Count, "the repeated request must still poll the job")
				require.Equal(t, i, s.logins())
			}

			// Starting a job: the login must not be sent as an async job.
			s.rotate()
			_, err := CallWithChecks(WithAsync(context.Background()), conn, http.MethodGet, NewUrl("_api", "version"), nil, []int{http.StatusOK})
			id, ok := IsAsyncJobInProgress(err)
			require.True(t, ok, "expected a job in progress, got %v", err)
			require.Equal(t, "42", id)
			require.Equal(t, 3, s.logins())
		})
	}
}

// A real 401 whose error body cannot be decoded into the output (here a slice,
// as in GetAllOptimizerRules) returns a JSON type error, not an ArangoError.
// The response status must still trigger a login.
func TestWrapAuthentication_401WithDecodeErrorLogsIn(t *testing.T) {
	var mu sync.Mutex
	var logins int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/_open/auth") {
			mu.Lock()
			logins++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"jwt":"good"}`))
			return
		}
		if r.Header.Get("Authorization") != "bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"error":true,"errorMessage":"User not authenticated","errorNum":11}`))
			return
		}
		_, _ = w.Write([]byte(`[{"name":"rule"}]`))
	}))
	t.Cleanup(srv.Close)

	conn := NewJWTAuthWrapper("root", "passwd")(NewHttpConnection(HttpConfiguration{
		Endpoint:    NewRoundRobinEndpoints([]string{srv.URL}),
		ContentType: ApplicationJSON,
	}))

	var rules []map[string]interface{}
	resp, err := CallGet(context.Background(), conn, NewUrl("_api", "query", "rules"), &rules)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.Code())
	require.Len(t, rules, 1)
	require.Equal(t, 1, logins)
}

// With the authentication wrapper outside the async wrapper, a local error
// carrying code 401 during async submission must not log in or repeat the
// request.
func TestWrapAuthentication_AsyncSubmitPreSend401DoesNotLogIn(t *testing.T) {
	var mu sync.Mutex
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	original := shared.ArangoError{HasError: true, Code: http.StatusUnauthorized, ErrorMessage: "pre-send 401"}
	var logins int
	conn := WrapAuthentication(func(context.Context, Connection) (Authentication, error) {
		logins++
		return nil, nil
	})(NewConnectionAsyncWrapper(NewHttpConnection(HttpConfiguration{
		Endpoint:    NewRoundRobinEndpoints([]string{srv.URL}),
		ContentType: ApplicationJSON,
	})))

	_, err := CallWithChecks(WithAsync(context.Background()), conn, http.MethodPost, NewUrl("_api", "document", "users"), nil,
		[]int{http.StatusCreated}, WithBody(unauthorizedInput{err: original}))
	require.ErrorIs(t, err, original)
	require.Zero(t, logins, "a local error must not trigger authentication")
	mu.Lock()
	defer mu.Unlock()
	require.Zero(t, requests)
}

// nilPointerResponse is a Response implementation whose Code panics on a nil
// receiver, like most pointer types.
type nilPointerResponse struct {
	baseResponse
	code int
}

func (r *nilPointerResponse) Code() int { return r.code }

type noResponseConnection struct {
	customConnection
	typedNil bool
	err      error
}

func (c *noResponseConnection) Do(context.Context, Request, interface{}, ...int) (Response, error) {
	if c.typedNil {
		var resp *nilPointerResponse
		return resp, c.err
	}
	return nil, c.err
}

// Without a response, an error with code 401 is not a server rejection: it can
// be a local error, or a wrapper may have dropped the response of a request the
// server already ran. It must be returned without a login or a repeat. A
// typed-nil response of another Response implementation must not panic.
func TestWrapAuthentication_NoResponse401ErrorDoesNotLogIn(t *testing.T) {
	for _, typedNil := range []bool{false, true} {
		t.Run(fmt.Sprintf("typedNil=%t", typedNil), func(t *testing.T) {
			original := shared.ArangoError{HasError: true, Code: http.StatusUnauthorized, ErrorMessage: "no response"}
			var logins int
			conn := WrapAuthentication(func(context.Context, Connection) (Authentication, error) {
				logins++
				return noopAuth{}, nil
			})(&noResponseConnection{typedNil: typedNil, err: original})

			require.NotPanics(t, func() {
				_, err := conn.Do(context.Background(), nil, nil)
				require.ErrorIs(t, err, original)
			})
			require.Zero(t, logins)
		})
	}
}

// The stored result of an async job can itself have status 401. It carries
// x-arango-async-id and has already been consumed by the fetch, so it must be
// returned, not fetched again.
func TestWrapAuthentication_AsyncJobResult401IsNotFetchedAgain(t *testing.T) {
	var mu sync.Mutex
	var logins, fetches int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/_open/auth"):
			logins++
			_, _ = w.Write([]byte(`{"jwt":"good"}`))
		case r.Header.Get("Authorization") != "bearer good":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"error":true,"errorMessage":"User not authenticated","errorNum":11}`))
		case r.Method == http.MethodPut && r.URL.Path == "/_api/job/7":
			fetches++
			if fetches > 1 {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":true,"errorMessage":"job not found","code":404,"errorNum":1202}`))
				return
			}
			w.Header().Set(ArangoHeaderAsyncIDKey, "7")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":true,"errorMessage":"denied by service","code":401,"errorNum":11}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)

	conn := NewConnectionAsyncWrapper(NewJWTAuthWrapper("root", "passwd")(NewHttpConnection(HttpConfiguration{
		Endpoint:    NewRoundRobinEndpoints([]string{srv.URL}),
		ContentType: ApplicationJSON,
	})))
	// Log in first, so that the fetch below carries a valid token.
	resp, err := CallGet(context.Background(), conn, NewUrl("_api", "version"), nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, resp.Code())

	resp, err = CallWithChecks(WithAsyncID(context.Background(), "7"), conn, http.MethodPost, NewUrl("_api", "document", "users"), nil,
		[]int{http.StatusOK})
	require.Error(t, err)
	require.NotNil(t, resp)
	require.Equal(t, http.StatusUnauthorized, resp.Code())
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, 1, fetches, "the job result must be fetched only once")
	require.Equal(t, 1, logins)
}

// A handler other than the authentication layer can write data and then answer
// 401. Its error number is not the one of the authentication layer, so the
// write must not be repeated, also when the caller does not allow 401 and gets
// it as an ArangoError.
func TestWrapAuthentication_ServiceLevel401IsNotRepeated(t *testing.T) {
	forHTTP1AndHTTP2(t, func(t *testing.T, useHTTP2 bool) {
		var mu sync.Mutex
		var logins, writes int
		srv := httptest.NewServer(h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case strings.HasSuffix(r.URL.Path, "/_open/auth"):
				logins++
				_, _ = w.Write([]byte(`{"jwt":"good"}`))
			case r.Header.Get("Authorization") != "bearer good":
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"code":401,"error":true,"errorMessage":"User not authenticated","errorNum":11}`))
			default:
				// A 401 from a handler that has already written data.
				writes++
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":true,"errorNum":401,"errorMessage":"denied by service","code":401}`))
			}
		}), &http2.Server{}))
		t.Cleanup(srv.Close)

		endpoint := NewRoundRobinEndpoints([]string{srv.URL})
		var base Connection
		if useHTTP2 {
			config := DefaultHTTP2ConfigurationWrapper(endpoint, false)
			config.ContentType = ApplicationJSON
			base = NewHttp2Connection(config)
		} else {
			base = NewHttpConnection(HttpConfiguration{Endpoint: endpoint, ContentType: ApplicationJSON})
		}
		conn := NewJWTAuthWrapper("root", "passwd")(base)

		call := func() error {
			_, err := CallWithChecks(context.Background(), conn, http.MethodPost, NewUrl("service", "write"), nil,
				[]int{http.StatusOK}, WithBody(map[string]string{"k": "v"}))
			return err
		}

		// No token yet: the authentication layer rejects, the wrapper logs in
		// and repeats once, and the service answers 401 after its write.
		err := call()
		require.True(t, shared.IsArangoErrorWithErrorNum(err, 401), "the service error must reach the caller: %v", err)
		// With a valid token, the service 401 is returned without a login.
		err = call()
		require.True(t, shared.IsArangoErrorWithErrorNum(err, 401), "the service error must reach the caller: %v", err)

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, 1, logins)
		require.Equal(t, 2, writes, "each call must reach the service exactly once")
	})
}

func forHTTP1AndHTTP2(t *testing.T, f func(t *testing.T, useHTTP2 bool)) {
	t.Run("HTTP1", func(t *testing.T) { f(t, false) })
	t.Run("HTTP2", func(t *testing.T) { f(t, true) })
}

// A handler other than the authentication layer can write data and then answer
// 401 with errorNum 401. When the caller allows any status and decodes into a
// slice, the error body cannot be decoded into the output and the caller gets a
// JSON type error, not an ArangoError. The HTTP connection reads the error
// number from the body itself, so the write is still not repeated.
func TestWrapAuthentication_HandlerLevel401WithSliceOutputIsNotRepeated(t *testing.T) {
	forHTTP1AndHTTP2(t, func(t *testing.T, useHTTP2 bool) {
		var mu sync.Mutex
		var logins, writes int
		srv := httptest.NewServer(h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case strings.HasSuffix(r.URL.Path, "/_open/auth"):
				logins++
				_, _ = w.Write([]byte(`{"jwt":"good"}`))
			case r.Header.Get("Authorization") != "bearer good":
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"code":401,"error":true,"errorMessage":"User not authenticated","errorNum":11}`))
			default:
				writes++
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":true,"errorNum":401,"errorMessage":"denied by service","code":401}`))
			}
		}), &http2.Server{}))
		t.Cleanup(srv.Close)

		endpoint := NewRoundRobinEndpoints([]string{srv.URL})
		var base Connection
		if useHTTP2 {
			config := DefaultHTTP2ConfigurationWrapper(endpoint, false)
			config.ContentType = ApplicationJSON
			base = NewHttp2Connection(config)
		} else {
			base = NewHttpConnection(HttpConfiguration{Endpoint: endpoint, ContentType: ApplicationJSON})
		}
		conn := NewJWTAuthWrapper("root", "passwd")(base)

		for i := 0; i < 2; i++ {
			var out []map[string]interface{}
			resp, err := CallPost(context.Background(), conn, NewUrl("service", "write"), &out, map[string]string{"k": "v"})
			require.Error(t, err, "the error body does not fit the slice")
			require.NotNil(t, resp)
			require.Equal(t, http.StatusUnauthorized, resp.Code())
		}

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, 1, logins, "only the first call, which had no token, logs in")
		require.Equal(t, 2, writes, "each call must reach the handler exactly once")
	})
}

// A 401 without an ArangoDB error body, for example from a proxy, gives no
// error number. When it comes back without an error, the status decides, as
// before this change: the wrapper logs in and repeats once.
func TestWrapAuthentication_401WithoutErrorBodyLogsIn(t *testing.T) {
	var mu sync.Mutex
	var logins int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/_open/auth") {
			logins++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jwt":"good"}`))
			return
		}
		if r.Header.Get("Authorization") != "bearer good" {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("Unauthorized"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"3.12.0"}`))
	}))
	t.Cleanup(srv.Close)

	conn := NewJWTAuthWrapper("root", "passwd")(NewHttpConnection(HttpConfiguration{
		Endpoint:    NewRoundRobinEndpoints([]string{srv.URL}),
		ContentType: ApplicationJSON,
	}))
	resp, err := CallGet(context.Background(), conn, NewUrl("_api", "version"), nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.Code())
	require.Equal(t, 1, logins)
}

// A 401 without an ArangoDB error body that cannot be decoded into the output
// comes back as a decoding error. Its sender is unknown, so it is not
// repeated, as before this change.
func TestWrapAuthentication_401WithoutErrorBodyAndDecodeErrorIsNotRepeated(t *testing.T) {
	var mu sync.Mutex
	var logins, requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/_open/auth") {
			logins++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jwt":"good"}`))
			return
		}
		requests++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`"Unauthorized"`))
	}))
	t.Cleanup(srv.Close)

	conn := NewJWTAuthWrapper("root", "passwd")(NewHttpConnection(HttpConfiguration{
		Endpoint:    NewRoundRobinEndpoints([]string{srv.URL}),
		ContentType: ApplicationJSON,
	}))
	var out []map[string]interface{}
	resp, err := CallPost(context.Background(), conn, NewUrl("service", "write"), &out, map[string]string{"k": "v"})
	require.Error(t, err)
	require.NotNil(t, resp)
	require.Equal(t, http.StatusUnauthorized, resp.Code())

	mu.Lock()
	defer mu.Unlock()
	require.Zero(t, logins)
	require.Equal(t, 1, requests, "the request must be sent once")
}

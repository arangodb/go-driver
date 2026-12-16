//
// DISCLAIMER
//
// Copyright 2020-2023 ArangoDB GmbH, Cologne, Germany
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
	"io"
	"net/http"
	"reflect"
	"sync"

	"github.com/pkg/errors"

	"github.com/arangodb/go-driver/v3/arangodb/shared"
)

type AuthenticationGetter func(ctx context.Context, conn Connection) (Authentication, error)

func WrapAuthentication(getter AuthenticationGetter) Wrapper {
	return func(c Connection) Connection {
		return &wrapAuthentication{
			getter:     getter,
			Connection: c,
		}
	}
}

type wrapAuthentication struct {
	getter AuthenticationGetter
	Connection

	// lock guards generation and serializes logins.
	lock sync.Mutex
	// generation counts successful logins.
	generation uint64
}

// loginAuth identifies the login that supplied an authentication snapshot.
type loginAuth struct {
	Authentication
	generation uint64
	owner      *wrapAuthentication
}

type authenticationCallKey struct{}

// authenticationCall follows a logical call through wrappers that replace its
// request. Its lifetime belongs to the call context, and it retains no requests.
// Connections that do not record their authentication leave known false.
type authenticationCall struct {
	owner      *wrapAuthentication
	lock       sync.Mutex
	generation uint64
	known      bool
}

func (w *wrapAuthentication) trackCall(ctx context.Context) (context.Context, *authenticationCall) {
	call := &authenticationCall{owner: w}
	return context.WithValue(contextOrBackground(ctx), authenticationCallKey{}, call), call
}

func (c *authenticationCall) snapshot() (uint64, bool) {
	c.lock.Lock()
	defer c.lock.Unlock()
	return c.generation, c.known
}

// recordAuthentication records the exact snapshot selected by the transport,
// including a known absence of authentication while another call logs in.
func recordAuthentication(ctx context.Context, auth Authentication) {
	if ctx == nil {
		return
	}
	call, ok := ctx.Value(authenticationCallKey{}).(*authenticationCall)
	if !ok {
		return
	}
	call.lock.Lock()
	defer call.lock.Unlock()
	call.generation, call.known = 0, auth == nil
	if a, ok := auth.(*loginAuth); ok && a.owner == call.owner {
		call.generation, call.known = a.generation, true
	}
}

// Do performs the request. On 401 Unauthorized it logs in and repeats the
// request once. The server does not run a request that it rejects with 401,
// so repeating it cannot apply a write twice.
func (w *wrapAuthentication) Do(ctx context.Context, request Request, output interface{}, allowedStatusCodes ...int) (Response, error) {
	ctx, call := w.trackCall(ctx)

	r, err := w.Connection.Do(ctx, request, output, allowedStatusCodes...)
	if !isUnauthorized(r, err) {
		return r, err
	}

	sent, known := call.snapshot()
	if err := w.reAuth(ctx, sent, known); err != nil {
		return nil, err
	}

	return w.Connection.Do(ctx, request, output, allowedStatusCodes...)
}

// isUnauthorized reports whether the server rejected a request with
// 401 Unauthorized. Only a received response proves that, and its status
// decides, whatever the error. Do returns the 401 as an error when
// allowedStatusCodes do not include it (for example in ReadDocuments and
// DeleteDocuments), and as a response without an error otherwise. Do also
// returns decoding errors with a successful response: the server has then
// already run the request, so it must not be repeated, even if the error
// carries code 401. Without a response no rejection is known, so network
// errors, local encoding or authentication errors, and errors from wrappers
// that drop the response are returned as they are, even with code 401. A
// fetched async job result carries the x-arango-async-id header and the status
// of the job, not a rejection of the fetch: fetching it again would find no
// result, so it is never repeated. When the 401 comes back as an ArangoError,
// its error number tells who sent it: the authentication layer of ArangoDB
// answers with ErrForbidden (11). Any other number does not come from the
// authentication layer, and the handler that sent it may already have written
// data, so the request is not repeated.
func isUnauthorized(r Response, err error) bool {
	// The HTTP transport returns a typed-nil *httpResponse when no response was
	// received. Another Response implementation may do the same, and its Code
	// method can panic on a nil receiver.
	if r == nil || isNilPointer(r) {
		return false
	}
	if r.Code() != http.StatusUnauthorized || r.Header(ArangoHeaderAsyncIDKey) != "" {
		return false
	}
	// The HTTP connection reads the error number from the body itself, also
	// when the output of the caller cannot hold the error body.
	if hr, ok := r.(*httpResponse); ok && hr.unauthorized != unauthorizedUnknown {
		return hr.unauthorized == unauthorizedByAuthentication
	}
	// Without an ArangoDB error number, behave as before: repeat a 401 that
	// came back without an error, and repeat a 401 error only if it carries
	// the error number of the authentication layer.
	if err != nil {
		return shared.IsArangoErrorWithErrorNum(err, shared.ErrForbidden)
	}
	return true
}

func isNilPointer(v interface{}) bool {
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// Stream performs HTTP request.
// It returns the response and body reader to read the data from there.
// The caller is responsible to free the response body.
func (w *wrapAuthentication) Stream(ctx context.Context, request Request) (Response, io.ReadCloser, error) {
	ctx, call := w.trackCall(ctx)

	r, body, err := w.Connection.Stream(ctx, request)
	if err != nil {
		return nil, nil, err
	}

	if r.Code() != http.StatusUnauthorized {
		return r, body, err
	}

	if body != nil {
		body.Close()
	}

	sent, known := call.snapshot()
	if err := w.reAuth(ctx, sent, known); err != nil {
		return nil, nil, err
	}

	return w.Connection.Stream(ctx, request)
}

// reAuth logs in again if the rejected token came from the latest login, if
// the connection has no token, or if the token of the request is unknown
// (known is false). If a newer login has succeeded since, the caller only
// repeats its request with the new token.
func (w *wrapAuthentication) reAuth(ctx context.Context, sent uint64, known bool) error {
	w.lock.Lock()
	defer w.lock.Unlock()

	if known && sent != w.generation && w.Connection.GetAuthentication() != nil {
		return nil
	}

	// The connection has no token while the login runs, and keeps none if the
	// login fails: every request that then gets 401 logs in again.
	if err := w.Connection.SetAuthentication(nil); err != nil {
		return err
	}

	// The login is a separate call. It must not inherit async flags, or
	// AsyncConnectionWrapper turns it into a job poll or an async job. It must
	// not record its authentication in the record of the call being repeated.
	loginCtx := context.WithValue(ctx, keyAsyncRequest, false)
	loginCtx = context.WithValue(loginCtx, keyAsyncID, nil)
	loginCtx = context.WithValue(loginCtx, authenticationCallKey{}, nil)
	a, err := w.getter(loginCtx, w.Connection)
	if err != nil {
		return err
	}

	w.generation++
	if a != nil {
		a = &loginAuth{Authentication: a, generation: w.generation, owner: w}
	}
	return w.Connection.SetAuthentication(a)
}

// GetAuthentication returns the authentication from the latest login.
func (w *wrapAuthentication) GetAuthentication() Authentication {
	auth := w.Connection.GetAuthentication()
	if a, ok := auth.(*loginAuth); ok {
		return a.Authentication
	}
	return auth
}

func (w *wrapAuthentication) SetAuthentication(_ Authentication) error {
	return errors.Errorf("Unable to override authentication when it wrapped by Authentication wrapper")
}

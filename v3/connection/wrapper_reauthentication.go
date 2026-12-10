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
	// sent maps a request that is in progress to the generation of the token
	// that was put on it. A request without an entry was sent without a token.
	// Only pointer requests are tracked (see trackKey).
	sent sync.Map
}

// loginAuth is the authentication that the wrapper puts on the connection after
// a login. It records which login produced the token of each request.
type loginAuth struct {
	Authentication
	generation uint64
	sent       *sync.Map
}

func (a *loginAuth) RequestModifier(r Request) error {
	if key, ok := trackKey(r); ok {
		a.sent.Store(key, a.generation)
	}
	return a.Authentication.RequestModifier(r)
}

// trackKey returns the map key for request. Only pointers are used: they are
// always valid map keys and keep their identity when passed on. Request is a
// public interface, and a custom implementation may be a value type that
// cannot be a map key, such as a struct with a slice field.
func trackKey(request Request) (interface{}, bool) {
	if v := reflect.ValueOf(request); v.Kind() == reflect.Pointer {
		return request, true
	}
	return nil, false
}

// Do performs the request. On 401 Unauthorized it logs in and repeats the
// request once. The server does not run a request that it rejects with 401,
// so repeating it cannot apply a write twice.
func (w *wrapAuthentication) Do(ctx context.Context, request Request, output interface{}, allowedStatusCodes ...int) (Response, error) {
	defer w.forget(request)

	r, err := w.Connection.Do(ctx, request, output, allowedStatusCodes...)
	if !isUnauthorized(r, err) {
		return r, err
	}

	sent, known := w.sentGeneration(request)
	if err := w.reAuth(ctx, sent, known); err != nil {
		return nil, err
	}

	return w.Connection.Do(ctx, request, output, allowedStatusCodes...)
}

// isUnauthorized reports whether the server rejected a request with
// 401 Unauthorized. Do returns the 401 as an error when allowedStatusCodes do
// not include it (for example in ReadDocuments and DeleteDocuments), and as a
// response without an error otherwise. Check the error first: after a network
// error, r may hold a nil response.
func isUnauthorized(r Response, err error) bool {
	if err != nil {
		return shared.IsUnauthorized(err)
	}
	return r != nil && r.Code() == http.StatusUnauthorized
}

// Stream performs HTTP request.
// It returns the response and body reader to read the data from there.
// The caller is responsible to free the response body.
func (w *wrapAuthentication) Stream(ctx context.Context, request Request) (Response, io.ReadCloser, error) {
	defer w.forget(request)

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

	sent, known := w.sentGeneration(request)
	if err := w.reAuth(ctx, sent, known); err != nil {
		return nil, nil, err
	}

	return w.Connection.Stream(ctx, request)
}

// sentGeneration returns the login generation of the token that request was
// sent with, or 0 if it was sent without a token. known is false if the request
// is not tracked; then the token it was sent with is unknown.
func (w *wrapAuthentication) sentGeneration(request Request) (generation uint64, known bool) {
	key, ok := trackKey(request)
	if !ok {
		return 0, false
	}
	if g, ok := w.sent.Load(key); ok {
		return g.(uint64), true
	}
	return 0, true
}

// forget removes the tracking entry of a finished request.
func (w *wrapAuthentication) forget(request Request) {
	if key, ok := trackKey(request); ok {
		w.sent.Delete(key)
	}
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

	a, err := w.getter(ctx, w.Connection)
	if err != nil {
		return err
	}

	w.generation++
	if a != nil {
		a = &loginAuth{Authentication: a, generation: w.generation, sent: &w.sent}
	}
	return w.Connection.SetAuthentication(a)
}

// GetAuthentication returns the authentication from the latest login.
func (w *wrapAuthentication) GetAuthentication() Authentication {
	if a, ok := w.Connection.GetAuthentication().(*loginAuth); ok {
		return a.Authentication
	}
	return w.Connection.GetAuthentication()
}

func (w *wrapAuthentication) SetAuthentication(_ Authentication) error {
	return errors.Errorf("Unable to override authentication when it wrapped by Authentication wrapper")
}

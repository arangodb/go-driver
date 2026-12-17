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

package arangodb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/arangodb/go-driver/v3/arangodb/shared"
	"github.com/arangodb/go-driver/v3/connection"
)

func TestShutdownWithOptions(t *testing.T) {
	tests := map[string]struct {
		opts      *ShutdownOptions
		wantQuery url.Values
	}{
		"nil options": {
			wantQuery: url.Values{},
		},
		"empty options": {
			opts:      &ShutdownOptions{},
			wantQuery: url.Values{},
		},
		"remove from cluster": {
			opts:      &ShutdownOptions{RemoveFromCluster: true},
			wantQuery: url.Values{"remove_from_cluster": {"1"}},
		},
		"graceful": {
			opts:      &ShutdownOptions{Graceful: true},
			wantQuery: url.Values{"soft": {"true"}},
		},
		"remove from cluster and graceful": {
			opts:      &ShutdownOptions{RemoveFromCluster: true, Graceful: true},
			wantQuery: url.Values{"remove_from_cluster": {"1"}, "soft": {"true"}},
		},
	}

	for testName, test := range tests {
		t.Run(testName, func(t *testing.T) {
			var method, path string
			var query url.Values
			client := newShutdownClient(t, func(w http.ResponseWriter, r *http.Request) {
				method, path, query = r.Method, r.URL.Path, r.URL.Query()
				w.Header().Set("Content-Type", connection.ApplicationJSON)
				_, _ = w.Write([]byte(`"OK"`))
			})

			require.NoError(t, client.ShutdownWithOptions(context.Background(), test.opts))
			require.Equal(t, http.MethodDelete, method)
			require.Equal(t, "/_admin/shutdown", path)
			require.Equal(t, test.wantQuery, query)
		})
	}
}

func TestShutdownWithOptionsError(t *testing.T) {
	client := newShutdownClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", connection.ApplicationJSON)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":true,"code":403,"errorNum":11,"errorMessage":"forbidden"}`))
	})

	err := client.ShutdownWithOptions(context.Background(), &ShutdownOptions{RemoveFromCluster: true})
	require.True(t, shared.IsForbidden(err), "unexpected error: %v", err)
	require.True(t, shared.IsArangoErrorWithErrorNum(err, shared.ErrForbidden), "unexpected error: %v", err)
	require.ErrorContains(t, err, "forbidden")
}

func newShutdownClient(t *testing.T, handler http.HandlerFunc) Client {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return NewClient(connection.NewHttpConnection(connection.HttpConfiguration{
		Endpoint:    connection.NewRoundRobinEndpoints([]string{server.URL}),
		ContentType: connection.ApplicationJSON,
	}))
}

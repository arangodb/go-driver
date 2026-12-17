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
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/arangodb/go-driver/v2/arangodb/shared"
	"github.com/arangodb/go-driver/v2/connection"
)

// newNumberOfServersClient returns a client for a server that answers GET /_admin/cluster/numberOfServers
// with the given HTTP status and body.
func newNumberOfServersClient(t *testing.T, status int, body string) Client {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_admin/cluster/numberOfServers" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", connection.ApplicationJSON)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return NewClient(connection.NewHttpConnection(connection.HttpConfiguration{
		Endpoint:    connection.NewRoundRobinEndpoints([]string{server.URL}),
		ContentType: connection.ApplicationJSON,
	}))
}

func TestNumberOfServers(t *testing.T) {
	tests := map[string]struct {
		body string
		want NumberOfServersResponse
	}{
		"cleaned out server and counts not set": {
			body: `{"error":false,"code":200,"cleanedServers":["PRMR-1"],"numberOfCoordinators":null,"numberOfDBServers":null}`,
			want: NumberOfServersResponse{CleanedServerIDs: []ServerID{"PRMR-1"}},
		},
		"counts set": {
			body: `{"error":false,"code":200,"cleanedServers":["PRMR-1","PRMR-2"],"numberOfCoordinators":2,"numberOfDBServers":3}`,
			want: NumberOfServersResponse{
				NoCoordinators:   2,
				NoDBServers:      3,
				CleanedServerIDs: []ServerID{"PRMR-1", "PRMR-2"},
			},
		},
		"no cleaned out servers": {
			body: `{"error":false,"code":200,"cleanedServers":[],"numberOfCoordinators":1,"numberOfDBServers":2}`,
			want: NumberOfServersResponse{NoCoordinators: 1, NoDBServers: 2, CleanedServerIDs: []ServerID{}},
		},
	}

	for testName, test := range tests {
		t.Run(testName, func(t *testing.T) {
			client := newNumberOfServersClient(t, http.StatusOK, test.body)

			got, err := client.NumberOfServers(context.Background())
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}

func TestIsCleanedOut(t *testing.T) {
	client := newNumberOfServersClient(t, http.StatusOK,
		`{"error":false,"code":200,"cleanedServers":["PRMR-1"],"numberOfCoordinators":null,"numberOfDBServers":null}`)

	cleanedOut, err := client.IsCleanedOut(context.Background(), "PRMR-1")
	require.NoError(t, err)
	require.True(t, cleanedOut)

	cleanedOut, err = client.IsCleanedOut(context.Background(), "PRMR-2")
	require.NoError(t, err)
	require.False(t, cleanedOut)
}

func TestNumberOfServersError(t *testing.T) {
	client := newNumberOfServersClient(t, http.StatusForbidden,
		`{"error":true,"code":403,"errorNum":11,"errorMessage":"forbidden"}`)

	_, err := client.NumberOfServers(context.Background())
	require.True(t, shared.IsForbidden(err), "unexpected error: %v", err)

	cleanedOut, err := client.IsCleanedOut(context.Background(), "PRMR-1")
	require.True(t, shared.IsForbidden(err), "unexpected error: %v", err)
	require.False(t, cleanedOut)
}

//
// DISCLAIMER
//
// Copyright 2021-2023 ArangoDB GmbH, Cologne, Germany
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
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_NewHttpConnection_RedirectConfiguration(t *testing.T) {
	eps := NewRoundRobinEndpoints([]string{"https://a:8529"})

	t.Run("default redirect behavior", func(t *testing.T) {
		conn := NewHttpConnection(HttpConfiguration{Endpoint: eps})
		hc, ok := conn.(*httpConnection)
		require.True(t, ok)
		require.Nil(t, hc.client.CheckRedirect)
	})

	t.Run("dont follow redirect", func(t *testing.T) {
		conn := NewHttpConnection(HttpConfiguration{
			Endpoint:           eps,
			DontFollowRedirect: true,
		})
		hc, ok := conn.(*httpConnection)
		require.True(t, ok)
		require.NotNil(t, hc.client.CheckRedirect)

		err := hc.client.CheckRedirect(&http.Request{}, nil)
		require.ErrorIs(t, err, http.ErrUseLastResponse)
	})
}

func Test_httpConnection_Decoder(t *testing.T) {
	tests := map[string]struct {
		contentType     string
		connContentType string
		wantDecoder     Decoder
	}{
		"JSON response decoder": {
			contentType: ApplicationJSON,
			wantDecoder: getJsonDecoder(),
		},
		"Bytes response decoder": {
			contentType: PlainText,
			wantDecoder: getBytesDecoder(),
		},
		"JSON HTTP connection decoder": {
			connContentType: ApplicationJSON,
			wantDecoder:     getJsonDecoder(),
		},
		"Bytes HTTP connection decoder": {
			connContentType: PlainText,
			wantDecoder:     getBytesDecoder(),
		},
		"default decoder": {
			wantDecoder: getJsonDecoder(),
		},
	}

	for testName, test := range tests {
		t.Run(testName, func(t *testing.T) {
			conn := &httpConnection{contentType: test.connContentType}
			decoder := conn.Decoder(test.contentType)

			require.NotNil(t, decoder)
			assert.Equal(t, test.wantDecoder, decoder)
		})
	}
}

func Test_httpConnection_NewRequest(t *testing.T) {
	eps := []string{
		"https://a:8529", "https://a:8539", "https://b:8529",
	}

	c := httpConnection{
		endpoint: NewRoundRobinEndpoints(eps),
	}

	j := 0
	for i := 0; i < 10; i++ {
		expectedEp := eps[j]
		req, err := c.NewRequest(http.MethodGet, "_api/version")
		require.NoError(t, err)
		require.Equal(t, expectedEp, req.Endpoint())
		require.True(t, strings.HasPrefix(req.URL(), expectedEp))
		j++
		if j >= len(eps) {
			j = 0
		}
	}
}

func Test_httpConnection_NewRequestWithEndpoint(t *testing.T) {
	c := httpConnection{
		endpoint: NewRoundRobinEndpoints([]string{"https://a:8529", "https://a:8539", "https://b:8529"}),
	}

	for i := 0; i < 10; i++ {
		ep := "https://a:8539"
		req, err := c.NewRequestWithEndpoint(ep, http.MethodGet, "_api/version")
		require.NoError(t, err)
		require.Equal(t, ep, req.Endpoint())
		require.True(t, strings.HasPrefix(req.URL(), ep))
	}
}

type closeCounter struct {
	io.Reader
	closes int
}

func (c *closeCounter) Close() error {
	c.closes++
	return nil
}

func Test_responseBody_ClosesUnderlyingBody(t *testing.T) {
	plain := []byte("hello")

	t.Run("gzip", func(t *testing.T) {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, err := zw.Write(plain)
		require.NoError(t, err)
		require.NoError(t, zw.Close())

		underlying := &closeCounter{Reader: bytes.NewReader(buf.Bytes())}
		body, err := responseBody(&http.Response{
			Header: http.Header{"Content-Encoding": []string{"gzip"}},
			Body:   underlying,
		})
		require.NoError(t, err)
		got, err := io.ReadAll(body)
		require.NoError(t, err)
		require.Equal(t, plain, got)
		require.NoError(t, body.Close())
		require.Equal(t, 1, underlying.closes)
	})

	t.Run("deflate", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zlib.NewWriter(&buf)
		_, err := zw.Write(plain)
		require.NoError(t, err)
		require.NoError(t, zw.Close())

		underlying := &closeCounter{Reader: bytes.NewReader(buf.Bytes())}
		body, err := responseBody(&http.Response{
			Header: http.Header{"Content-Encoding": []string{"deflate"}},
			Body:   underlying,
		})
		require.NoError(t, err)
		got, err := io.ReadAll(body)
		require.NoError(t, err)
		require.Equal(t, plain, got)
		require.NoError(t, body.Close())
		require.Equal(t, 1, underlying.closes)
	})

	t.Run("invalid gzip", func(t *testing.T) {
		underlying := &closeCounter{Reader: strings.NewReader("not-gzip")}
		_, err := responseBody(&http.Response{
			Header: http.Header{"Content-Encoding": []string{"gzip"}},
			Body:   underlying,
		})
		require.Error(t, err)
		require.Equal(t, 1, underlying.closes)
	})
}

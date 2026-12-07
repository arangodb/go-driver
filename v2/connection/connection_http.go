//
// DISCLAIMER
//
// Copyright 2020-2024 ArangoDB GmbH, Cologne, Germany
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

import "net/http"

// HttpConfiguration configures an HTTP/1.1 connection. Create it with
// DefaultHTTPConfigurationWrapper.
//
// AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with DefaultHTTP2ConfigurationWrapper, NewHttp2Connection, NewHttpConnection, TLS (RootCAs, private CA) or cluster endpoints.
type HttpConfiguration struct {
	Authentication Authentication
	Endpoint       Endpoint

	ContentType string

	ArangoDBConfig ArangoDBConfiguration

	Transport http.RoundTripper

	// DontFollowRedirect; if set, redirect will not be followed, response from the initial request will be returned without an error
	// DontFollowRedirect takes precendance over FailOnRedirect.
	DontFollowRedirect bool
}

func (h HttpConfiguration) getTransport() http.RoundTripper {
	if h.Transport != nil {
		return h.Transport
	}

	return &http.Transport{
		MaxIdleConns: 100,
	}
}

func (h HttpConfiguration) GetContentType() string {
	if h.ContentType == "" {
		return ApplicationJSON
	}

	return h.ContentType
}

// NewHttpConnection returns an HTTP/1.1 connection. Build config with
// DefaultHTTPConfigurationWrapper.
//
// AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with DefaultHTTP2ConfigurationWrapper, NewHttp2Connection, NewHttpConnection, TLS (RootCAs, private CA) or cluster endpoints.
func NewHttpConnection(config HttpConfiguration) Connection {
	c := newHttpConnection(config.getTransport(), config.ContentType, config.Endpoint, config.ArangoDBConfig)

	if config.DontFollowRedirect {
		c.client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // Do not wrap, standard library will not understand
		}
	}

	if a := config.Authentication; a != nil {
		c.authentication = a
	}

	c.streamSender = false

	return c
}

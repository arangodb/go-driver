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

import (
	"golang.org/x/net/http2"
)

// Http2Configuration configures an HTTP/2 connection. Create it with
// DefaultHTTP2ConfigurationWrapper.
//
// AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with DefaultHTTP2ConfigurationWrapper, NewHttp2Connection, NewHttpConnection, TLS (RootCAs, private CA) or cluster endpoints.
type Http2Configuration struct {
	Authentication Authentication
	Endpoint       Endpoint

	ContentType string

	ArangoDBConfig ArangoDBConfiguration

	Transport *http2.Transport
}

func (h Http2Configuration) getTransport() *http2.Transport {
	if h.Transport != nil {
		return h.Transport
	}

	return &http2.Transport{AllowHTTP: true}
}

func (h Http2Configuration) GetContentType() string {
	if h.ContentType == "" {
		return ApplicationJSON
	}

	return h.ContentType
}

// NewHttp2Connection returns an HTTP/2 connection. Build config with
// DefaultHTTP2ConfigurationWrapper.
// Warning: Ensure that VST is not enabled to avoid performance issues
//
// AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with DefaultHTTP2ConfigurationWrapper, NewHttp2Connection, NewHttpConnection, TLS (RootCAs, private CA) or cluster endpoints.
func NewHttp2Connection(config Http2Configuration) Connection {
	c := newHttpConnection(config.getTransport(), config.ContentType, config.Endpoint, config.ArangoDBConfig)

	if a := config.Authentication; a != nil {
		c.authentication = a
	}

	c.streamSender = true

	return c
}

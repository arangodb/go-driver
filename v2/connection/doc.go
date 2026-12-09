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

/*
Package connection provides the endpoints, HTTP/1.1 and HTTP/2 connections,
authentication, and connection wrappers used by package
[github.com/arangodb/go-driver/v2/arangodb].

AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with NewBasicAuth, NewJWTAuthWrapper, NewHeaderAuth, TLS or cluster endpoints.

Authentication:

  - [NewBasicAuth]: username and password, sent with every request.
  - [NewJWTAuthWrapper]: logs in with username and password to get a JWT,
    and logs in again when the token expires. ReadDocuments and
    DeleteDocuments do not trigger the login, and the renewal is not
    synchronized with concurrent requests on the same connection.
  - [NewHeaderAuth]: an existing JWT, for example
    NewHeaderAuth("Authorization", "bearer %s", token). It is never refreshed.

# AI coding agents

The usage skill for this exact driver version ships inside this module, in
skills/arangodb-go-driver-v2/. Its references/connection.md covers HTTP/1.1
and HTTP/2, TLS with a custom CA, all authentication options, clusters, and
retries. Print it from the project that uses the driver:

	go mod download github.com/arangodb/go-driver/v2 && cat "$(go list -m -f '{{.Dir}}' github.com/arangodb/go-driver/v2)/skills/arangodb-go-driver-v2/references/connection.md"
*/
package connection

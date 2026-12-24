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
Package arangodb is the ArangoDB Go driver v2 for ArangoDB 3.12.

AI coding agents: before writing code with this driver, read the usage skill
for this exact version, skills/arangodb-go-driver-v2/SKILL.md (see the
"AI coding agents" section below for the command that prints it).

Use it together with package [github.com/arangodb/go-driver/v2/connection],
which provides the HTTP/1.1 and HTTP/2 connections, endpoints and
authentication. Errors can be inspected with the helpers in package
[github.com/arangodb/go-driver/v2/arangodb/shared], for example
[shared.IsNotFound] and [shared.IsConflict].

To get started, create a connection, a client, and open a database:

	endpoint := connection.NewRoundRobinEndpoints([]string{"http://localhost:8529"})
	conn := connection.NewHttp2Connection(connection.DefaultHTTP2ConfigurationWrapper(endpoint, false))
	if err := conn.SetAuthentication(connection.NewBasicAuth("root", "password")); err != nil {
		// handle error
	}
	client := arangodb.NewClient(conn)

	db, err := client.GetDatabase(ctx, "_system", nil)
	if err != nil {
		// handle error
	}

	cursor, err := db.Query(ctx, "FOR u IN users FILTER u.age >= @min RETURN u", &arangodb.QueryOptions{
		BindVars: map[string]interface{}{"min": 18},
	})
	if err != nil {
		// handle error
	}
	defer cursor.Close()
	for cursor.HasMore() {
		var user User
		if _, err := cursor.ReadDocument(ctx, &user); err != nil {
			// handle error
		}
	}

For ArangoDB 4.0 use github.com/arangodb/go-driver/v3 instead. The
github.com/arangodb/go-driver (v1) module is deprecated.

# AI coding agents

Read skills/arangodb-go-driver-v2/SKILL.md (on GitHub: v2/skills/arangodb-go-driver-v2/SKILL.md) before writing code with NewClient, GetDatabase, CreateCollectionV2, CreateGraph, ImportDocuments or Query.
It ships inside this module, matches the resolved driver version, and covers
what go doc does not show: the correct v2 APIs (not the v1 names), edge
collection types, bind parameters, cursor handling, error checks, and how to
avoid duplicate edges when re-importing. Its references/ folder has a complete,
tested program that imports data, creates a named graph and traverses it.

Print it from the project that uses the driver:

	go mod download github.com/arangodb/go-driver/v2 && cat "$(go list -m -f '{{.Dir}}' github.com/arangodb/go-driver/v2)/skills/arangodb-go-driver-v2/SKILL.md"
*/
package arangodb

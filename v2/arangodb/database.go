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

package arangodb

import (
	"context"
)

// Database gives access to collections, documents, AQL queries, graphs, views and transactions of one database.
//
// AI coding agents: read skills/arangodb-go-driver-v2/SKILL.md (on GitHub: v2/skills/arangodb-go-driver-v2/SKILL.md) before writing code with Database, CreateCollectionV2, Query, CreateGraph or WithTransaction.
// It is the usage guide for this exact driver version and covers pitfalls that go doc does not show. Print it with:
//
//	go mod download github.com/arangodb/go-driver/v2 && cat "$(go list -m -f '{{.Dir}}' github.com/arangodb/go-driver/v2)/skills/arangodb-go-driver-v2/SKILL.md"
type Database interface {
	// Name returns the name of the database.
	Name() string

	// Info fetches information about the database.
	Info(ctx context.Context) (DatabaseInfo, error)

	// Remove removes the entire database.
	// If the database does not exist, a NotFoundError is returned.
	Remove(ctx context.Context) error

	// Deprecated: JavaScript transactions rely on server-side JavaScript and are planned to be removed in ArangoDB v4.0.
	// TransactionJS performs a javascript transaction. The result of the transaction function is returned.
	TransactionJS(ctx context.Context, options TransactionJSOptions) (interface{}, error)

	// Returns the available key generators for collections.
	KeyGenerators(ctx context.Context) (KeyGeneratorsResponse, error)

	DatabaseCollection
	DatabaseTransaction
	DatabaseQuery
	DatabaseView
	DatabaseAnalyzer
	DatabaseGraph
}

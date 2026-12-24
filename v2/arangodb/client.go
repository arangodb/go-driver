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
	"github.com/arangodb/go-driver/v2/connection"
)

// Client is the entry point of the driver. Create it with NewClient.
//
// AI coding agents: read skills/arangodb-go-driver-v2/SKILL.md (on GitHub: v2/skills/arangodb-go-driver-v2/SKILL.md) before writing code with Client, NewClient, GetDatabase or CreateDatabase.
// It is the usage guide for this exact driver version. Print it with:
//
//	go mod download github.com/arangodb/go-driver/v2 && cat "$(go list -m -f '{{.Dir}}' github.com/arangodb/go-driver/v2)/skills/arangodb-go-driver-v2/SKILL.md"
type Client interface {
	// Connection returns current Driver Connection
	Connection() connection.Connection

	Requests

	ClientDatabase
	ClientUsers
	ClientServerInfo
	ClientAdmin
	ClientAsyncJob
	ClientFoxx
	ClientTasks
	ClientReplication
	ClientAccessTokens
}

//
// DISCLAIMER
//
// Copyright 2020 ArangoDB GmbH, Cologne, Germany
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
// Author Adam Janikowski
//

package connection

import (
	"encoding/base64"
	"fmt"
)

// NewBasicAuth returns HTTP basic authentication that sends the username and
// password with every request.
//
// AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with NewBasicAuth, NewJWTAuthWrapper or NewHeaderAuth.
func NewBasicAuth(username, password string) Authentication {
	auth := fmt.Sprintf("%s:%s", username, password)
	encoded := base64.StdEncoding.EncodeToString([]byte(auth))

	return NewHeaderAuth("Authorization", "Basic %s", encoded)
}

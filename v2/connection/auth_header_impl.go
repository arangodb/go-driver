//
// DISCLAIMER
//
// Copyright 2020-2025 ArangoDB GmbH, Cologne, Germany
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
	"context"
	"fmt"
)

// NewHeaderAuth returns authentication that adds the header key to every
// request. When args are given, value is formatted with fmt.Sprintf.
//
// To use an existing JWT:
//
//	conn.SetAuthentication(connection.NewHeaderAuth("Authorization", "bearer %s", token))
//
// The token is never refreshed. After it expires, requests fail with
// 401 Unauthorized.
//
// AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with NewBasicAuth, NewJWTAuthWrapper or NewHeaderAuth.
func NewHeaderAuth(key, value string, args ...interface{}) Authentication {
	if len(args) > 0 {
		value = fmt.Sprintf(value, args...)
	}

	return &headerAuth{
		key:   key,
		value: value,
	}
}

type headerAuth struct {
	key, value string
}

func (b headerAuth) Init(ctx context.Context, c Connection) error {
	return nil
}

func (b headerAuth) Refresh(c Connection) error {
	return nil
}

func (b headerAuth) RequestModifier(r Request) error {
	r.AddHeader(b.key, b.value)

	return nil
}

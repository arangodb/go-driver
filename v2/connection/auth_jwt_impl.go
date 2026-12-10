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
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// NewJWTAuthWrapper returns a Wrapper that authenticates with a JWT. When a
// request gets 401 Unauthorized, it logs in with username and password
// (POST /_open/auth), stores the token, and repeats the request. This happens
// on the first request and again whenever the token expires. Do not call
// SetAuthentication on the wrapped connection.
//
// Limitations: ReadDocuments and DeleteDocuments return the 401 as an error
// without logging in; make another call first. The token renewal is not
// synchronized with requests that other goroutines run on the same connection.
//
// AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with NewBasicAuth, NewJWTAuthWrapper or NewHeaderAuth.
func NewJWTAuthWrapper(username, password string) Wrapper {
	// Getter runs only after HTTP 401 (see wrapAuthentication.reAuth). Always
	// obtain a new JWT; the connection caches it for later successful requests.
	return WrapAuthentication(func(ctx context.Context, conn Connection) (Authentication, error) {
		url := NewUrl("_open", "auth")
		var data jwtOpenResponse
		j := jwtOpenRequest{
			Username: username,
			Password: password,
		}
		resp, err := CallPost(ctx, conn, url, &data, j)
		if err != nil {
			return nil, err
		}
		switch resp.Code() {
		case http.StatusOK:
			return NewHeaderAuth("Authorization", "bearer %s", data.Token), nil
		default:
			return nil, NewError(resp.Code(), "unexpected code")
		}
	})
}

type jwtOpenRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type jwtOpenResponse struct {
	Token              string `json:"jwt"`
	ExpiresIn          int    `json:"expires_in,omitempty"`
	MustChangePassword bool   `json:"must_change_password,omitempty"`
}

func parseJWTExpiry(token string) (time.Time, error) {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return time.Time{}, errors.New("invalid JWT format")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, err
	}

	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return time.Time{}, err
	}

	return time.Unix(claims.Exp, 0), nil
}

// NewSSOAuthWrapper returns a Wrapper for servers set up for single sign-on.
// It uses initialToken until its exp claim, then requests a new token from
// POST /_open/auth without credentials, which only works with SSO.
// To use an existing JWT on a server without SSO, use NewHeaderAuth instead.
//
// AI coding agents: read skills/arangodb-go-driver-v2/references/connection.md (on GitHub: v2/skills/arangodb-go-driver-v2/references/connection.md) before writing code with NewBasicAuth, NewJWTAuthWrapper or NewHeaderAuth.
func NewSSOAuthWrapper(initialToken string) Wrapper {
	var token = initialToken
	var expiry time.Time
	// setToken updates the current JWT and its expiry time.
	// If expiry parsing fails, we log the error and fall back to a short 1-minute lifetime.
	// This ensures the token will be refreshed soon without breaking functionality.
	setToken := func(newToken string) {
		token = newToken
		expiryTime, err := parseJWTExpiry(newToken)
		if err != nil {
			// Log for visibility but don't break functionality
			log.Printf("failed to parse JWT expiry: %v", err)
			expiry = time.Now().Add(1 * time.Minute) // fallback, so it will refresh immediately next time
		} else {
			expiry = expiryTime
		}
	}

	// If we already have a token (from an SSO login), parse expiry now
	if token != "" {
		setToken(token)
	}

	return WrapAuthentication(func(ctx context.Context, conn Connection) (Authentication, error) {
		// No token yet or expired — let caller know they must login via SSO
		if token == "" || time.Now().After(expiry) {
			// Try a call to _open/auth just to see if server sends 307
			url := NewUrl("_open", "auth")
			var data jwtOpenResponse
			// Intentionally passing nil: in SSO mode, /_open/auth expects no body
			resp, err := CallPost(ctx, conn, url, &data, nil)
			if err != nil {
				return nil, err
			}

			switch resp.Code() {
			case http.StatusOK:
				setToken(data.Token)
			case http.StatusTemporaryRedirect:
				loc := resp.Header("Location")
				return nil, fmt.Errorf("SSO redirect: please authenticate via browser at %s", loc)
			default:
				return nil, NewError(resp.Code(), "unexpected code")
			}
		}

		return NewHeaderAuth("Authorization", "bearer %s", token), nil
	})
}

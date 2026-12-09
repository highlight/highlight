package graph

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/highlight-run/highlight/backend/env"
	"github.com/highlight-run/highlight/backend/model"
	"golang.org/x/oauth2"
)

func withLoginsDisabledForTest(t *testing.T, disabled bool) {
	t.Helper()

	previous := loginsDisabled
	loginsDisabled = disabled
	t.Cleanup(func() {
		loginsDisabled = previous
	})
}

func withAuthClientForTest(t *testing.T, client Client) {
	t.Helper()

	previous := AuthClient
	AuthClient = client
	t.Cleanup(func() {
		AuthClient = previous
	})
}

func withFrontendURIForTest(t *testing.T, frontendURI string) {
	t.Helper()

	previous := env.Config.FrontendUri
	env.Config.FrontendUri = frontendURI
	t.Cleanup(func() {
		env.Config.FrontendUri = previous
	})
}

func assertOAuthDeprecationResponse(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()

	if rec.Code != status {
		t.Fatalf("expected status %d, got %d: %s", status, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), loginDeprecatedMessage) {
		t.Fatalf("expected deprecation message, got %q", rec.Body.String())
	}
}

func assertClearedAuthCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) {
	t.Helper()

	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name != name {
			continue
		}
		if cookie.Value != "" {
			t.Fatalf("expected %q cookie to be cleared, got value %q", name, cookie.Value)
		}
		if cookie.MaxAge != -1 {
			t.Fatalf("expected %q cookie MaxAge -1, got %d", name, cookie.MaxAge)
		}
		if cookie.Expires.Unix() != 0 {
			t.Fatalf("expected %q cookie to expire at the Unix epoch, got %s", name, cookie.Expires)
		}
		return
	}
	t.Fatalf("expected %q cookie to be expired, got %v", name, rec.Result().Cookies())
}

func TestLoginsDisabledDefaultsToTrue(t *testing.T) {
	if !loginsDisabled {
		t.Fatal("loginsDisabled must default to true for the production deprecation")
	}
}

func TestOAuthLoginHandlersRefuseWhenLoginsDisabled(t *testing.T) {
	withLoginsDisabledForTest(t, true)
	client := &OAuthAuthClient{}

	tests := []struct {
		name    string
		method  string
		target  string
		handler http.HandlerFunc
	}{
		{
			name:    "login redirect",
			method:  http.MethodGet,
			target:  "/oauth/login",
			handler: client.handleRedirect,
		},
		{
			name:    "OAuth callback",
			method:  http.MethodGet,
			target:  "/oauth/callback",
			handler: client.handleOAuth2Callback,
		},
		{
			name:    "token validation",
			method:  http.MethodGet,
			target:  "/validate-token",
			handler: client.validateToken,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			rec := httptest.NewRecorder()

			tc.handler(rec, req)

			assertOAuthDeprecationResponse(t, rec, http.StatusForbidden)
		})
	}
}

func TestOAuthUpdateContextRejectsExistingSessionWhenLoginsDisabled(t *testing.T) {
	withLoginsDisabledForTest(t, true)
	client := &OAuthAuthClient{}
	req := httptest.NewRequest(http.MethodPost, "/private", strings.NewReader(`{"operationName":"GetAdmin"}`))
	req.Header.Set(tokenCookieName, "pre-existing-session-token")

	_, err := client.updateContextWithAuthenticatedUser(context.Background(), httptest.NewRecorder(), req, "pre-existing-session-token")
	if err == nil {
		t.Fatal("expected a pre-existing OAuth session to be rejected")
	}
	if !strings.Contains(err.Error(), loginDeprecatedMessage) {
		t.Fatalf("expected the deprecation error before OAuth token processing, got %q", err)
	}
}

func TestPrivateMiddlewareUsesRestoredUnauthorizedForDeprecatedOAuthSession(t *testing.T) {
	withLoginsDisabledForTest(t, true)
	withAuthClientForTest(t, &OAuthAuthClient{})

	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/private", strings.NewReader(`{"operationName":"GetAdmin"}`))
	req.Header.Set(tokenCookieName, "pre-existing-session-token")
	rec := httptest.NewRecorder()

	PrivateMiddleware(next).ServeHTTP(rec, req)

	assertOAuthDeprecationResponse(t, rec, http.StatusUnauthorized)
	if nextCalled {
		t.Fatal("the GraphQL handler must not be reached")
	}
}

func TestPrivateMiddlewareAllowsOAuthLogoutWhenLoginsDisabled(t *testing.T) {
	withLoginsDisabledForTest(t, true)
	withFrontendURIForTest(t, "https://app.example.com")

	client := &OAuthAuthClient{}
	withAuthClientForTest(t, client)

	for _, path := range []string{"/private/oauth/logout", "/oauth/logout"} {
		t.Run(path, func(t *testing.T) {
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				client.handleLogout(w, r)
			})
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req.Header.Set(tokenCookieName, "pre-existing-session-token")
			rec := httptest.NewRecorder()

			PrivateMiddleware(next).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected logout to clear cookies, got status %d: %s", rec.Code, rec.Body.String())
			}
			if !nextCalled {
				t.Fatal("expected the logout handler to be reached")
			}
			for _, name := range []string{stateCookieName, tokenCookieName, oauthClientIDCookieName} {
				assertClearedAuthCookie(t, rec, name)
			}
		})
	}

	t.Run("non-POST logout is not exempt", func(t *testing.T) {
		nextCalled := false
		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		})
		req := httptest.NewRequest(http.MethodGet, "/private/oauth/logout", nil)
		req.Header.Set(tokenCookieName, "pre-existing-session-token")
		rec := httptest.NewRecorder()

		PrivateMiddleware(next).ServeHTTP(rec, req)

		assertOAuthDeprecationResponse(t, rec, http.StatusUnauthorized)
		if nextCalled {
			t.Fatal("a non-POST logout request must not reach the handler")
		}
	})

	t.Run("GraphQL is not exempt", func(t *testing.T) {
		nextCalled := false
		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		})
		req := httptest.NewRequest(http.MethodPost, "/private", strings.NewReader(`{"operationName":"GetAdmin"}`))
		req.Header.Set(tokenCookieName, "pre-existing-session-token")
		rec := httptest.NewRecorder()

		PrivateMiddleware(next).ServeHTTP(rec, req)

		assertOAuthDeprecationResponse(t, rec, http.StatusUnauthorized)
		if nextCalled {
			t.Fatal("a GraphQL request must not reach the handler")
		}
	})
}

func TestCloudAuthClientUsesOAuthDeprecationForOAuthSessions(t *testing.T) {
	withLoginsDisabledForTest(t, true)
	withFrontendURIForTest(t, "https://app.example.com")

	oauthClient := &OAuthAuthClient{}
	withAuthClientForTest(t, &CloudAuthClient{oauthClient: oauthClient})

	newOAuthRequest := func(method, target string) *http.Request {
		req := httptest.NewRequest(method, target, nil)
		req.Header.Set(tokenCookieName, "pre-existing-session-token")
		req.AddCookie(&http.Cookie{Name: oauthClientIDCookieName, Value: "oauth-client-id"})
		return req
	}

	t.Run("GraphQL session", func(t *testing.T) {
		nextCalled := false
		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		})
		rec := httptest.NewRecorder()

		PrivateMiddleware(next).ServeHTTP(rec, newOAuthRequest(http.MethodPost, "/private"))

		assertOAuthDeprecationResponse(t, rec, http.StatusUnauthorized)
		if nextCalled {
			t.Fatal("the GraphQL handler must not be reached for an OAuth session")
		}
	})

	t.Run("logout", func(t *testing.T) {
		nextCalled := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			oauthClient.handleLogout(w, r)
		})
		rec := httptest.NewRecorder()

		PrivateMiddleware(next).ServeHTTP(rec, newOAuthRequest(http.MethodPost, "/private/oauth/logout"))

		if rec.Code != http.StatusOK {
			t.Fatalf("expected OAuth logout to clear cookies, got status %d: %s", rec.Code, rec.Body.String())
		}
		if !nextCalled {
			t.Fatal("expected the OAuth logout handler to be reached")
		}
		for _, name := range []string{stateCookieName, tokenCookieName, oauthClientIDCookieName} {
			assertClearedAuthCookie(t, rec, name)
		}
	})
}

func TestWebsocketInitializationRejectsOAuthSessionWhenLoginsDisabled(t *testing.T) {
	withLoginsDisabledForTest(t, true)
	withAuthClientForTest(t, &OAuthAuthClient{})

	init := WebsocketInitializationFunction()
	_, payload, err := init(context.Background(), transport.InitPayload{"token": "pre-existing-session-token"})
	if err == nil {
		t.Fatal("expected websocket initialization to reject the OAuth session")
	}
	if payload == nil {
		t.Fatal("expected the websocket init payload to be returned with the error")
	}
	if !strings.Contains(err.Error(), loginDeprecatedMessage) {
		t.Fatalf("expected the deprecation error, got %q", err)
	}
}

func TestLoginsDisabledFalseRestoresOAuthPath(t *testing.T) {
	withLoginsDisabledForTest(t, false)
	withFrontendURIForTest(t, "https://app.example.com")

	t.Run("existing-session processing", func(t *testing.T) {
		client := &OAuthAuthClient{}
		req := httptest.NewRequest(http.MethodPost, "/private", nil)

		_, err := client.updateContextWithAuthenticatedUser(context.Background(), httptest.NewRecorder(), req, "some-token")
		if err == nil {
			t.Fatal("expected the restored OAuth token processing to run")
		}
		if strings.Contains(err.Error(), loginDeprecatedMessage) {
			t.Fatalf("the deprecation gate must not run when loginsDisabled is false, got %q", err)
		}
		if !strings.Contains(err.Error(), "error getting oidc provider") {
			t.Fatalf("expected the original OIDC setup path, got %q", err)
		}
	})

	t.Run("token validation", func(t *testing.T) {
		client := &OAuthAuthClient{}
		req := httptest.NewRequest(http.MethodGet, "/validate-token", nil)
		rec := httptest.NewRecorder()

		client.validateToken(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected the original missing-cookie response %d, got %d: %s", http.StatusUnauthorized, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), loginDeprecatedMessage) {
			t.Fatalf("the deprecation gate must not run when loginsDisabled is false, got %q", rec.Body.String())
		}
	})

	t.Run("login redirect", func(t *testing.T) {
		client := &OAuthAuthClient{
			oauthClientsByID: map[string]*OAuthClient{
				"client-id": {
					domains: []string{"example.com"},
					oauthConfig: &oauth2.Config{
						ClientID:    "client-id",
						RedirectURL: "https://app.example.com/private/oauth/callback",
						Endpoint: oauth2.Endpoint{
							AuthURL: "https://idp.example.com/auth",
						},
					},
				},
			},
		}
		req := httptest.NewRequest(http.MethodGet, "/oauth/login", nil)
		req.AddCookie(&http.Cookie{Name: oauthClientIDCookieName, Value: "client-id"})
		rec := httptest.NewRecorder()

		client.handleRedirect(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("expected the original OAuth redirect response %d, got %d: %s", http.StatusFound, rec.Code, rec.Body.String())
		}
		if location := rec.Header().Get("Location"); !strings.HasPrefix(location, "https://idp.example.com/auth?") {
			t.Fatalf("expected the original identity-provider redirect, got %q", location)
		}
	})

	t.Run("OAuth callback", func(t *testing.T) {
		client := &OAuthAuthClient{}
		req := httptest.NewRequest(http.MethodGet, "/oauth/callback", nil)
		rec := httptest.NewRecorder()

		client.handleOAuth2Callback(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected the original missing-state response %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "state not found") {
			t.Fatalf("expected the original callback validation, got %q", rec.Body.String())
		}
	})
}

func TestNonOAuthAuthenticationIsNotGatedByLoginsDisabled(t *testing.T) {
	withLoginsDisabledForTest(t, true)

	t.Run("simple/demo auth", func(t *testing.T) {
		client := &SimpleAuthClient{}
		ctx, err := client.updateContextWithAuthenticatedUser(context.Background(), httptest.NewRecorder(), nil, "")
		if err != nil {
			t.Fatalf("simple/demo auth must remain usable, got %v", err)
		}
		if uid := ctx.Value(model.ContextKeys.UID); uid != "demo@example.com" {
			t.Fatalf("expected the original simple/demo identity, got %v", uid)
		}
	})

	t.Run("password token validation", func(t *testing.T) {
		client := &PasswordAuthClient{}
		ctx := context.WithValue(context.Background(), model.ContextKeys.UID, "user@example.com")
		ctx = context.WithValue(ctx, model.ContextKeys.Email, "user@example.com")
		req := httptest.NewRequest(http.MethodGet, "/validate-token", nil).WithContext(ctx)
		rec := httptest.NewRecorder()

		client.validateToken(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected the original password token validation response %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "user@example.com") {
			t.Fatalf("expected the original password user response, got %q", rec.Body.String())
		}
	})

	t.Run("password login", func(t *testing.T) {
		previousPassword := adminPassword
		adminPassword = "test-password"
		t.Cleanup(func() {
			adminPassword = previousPassword
		})

		client := &PasswordAuthClient{}
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"user@example.com","password":"test-password"}`))
		rec := httptest.NewRecorder()

		client.handleLogin(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected the original password login response %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
		var response map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("expected a JSON login response, got %q: %v", rec.Body.String(), err)
		}
		if token, ok := response["token"].(string); !ok || token == "" {
			t.Fatalf("expected the original password login token, got %v", response["token"])
		}
	})
}

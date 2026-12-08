package graph

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"firebase.google.com/go/auth"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/go-chi/chi"
	"github.com/highlight-run/highlight/backend/env"
	"github.com/highlight-run/highlight/backend/model"
	"github.com/highlight-run/highlight/backend/util"
	"github.com/lib/pq"
	"github.com/openlyinc/pointy"
)

type fakeAuthClient struct {
	uid string
}

func (f *fakeAuthClient) updateContextWithAuthenticatedUser(ctx context.Context, _ http.ResponseWriter, _ *http.Request, _ string) (context.Context, error) {
	return context.WithValue(ctx, model.ContextKeys.UID, f.uid), nil
}

func (f *fakeAuthClient) GetUser(_ context.Context, _ string) (*auth.UserRecord, error) {
	return nil, nil
}

func (f *fakeAuthClient) SetupListeners(_ chi.Router) {}

type allowlistedLoginFixture struct {
	workspace model.Workspace
	admin     model.Admin
	project   model.Project
}

func createAllowlistedLoginFixture(t *testing.T) allowlistedLoginFixture {
	t.Helper()

	workspace := model.Workspace{Name: pointy.String("formerly allowlisted")}
	if err := DB.Create(&workspace).Error; err != nil {
		t.Fatal(err)
	}
	admin := model.Admin{
		UID:   pointy.String("allowlisted-admin"),
		Email: pointy.String("allowlisted@example.com"),
	}
	if err := DB.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	if err := DB.Create(&model.WorkspaceAdmin{
		AdminID:     admin.ID,
		WorkspaceID: workspace.ID,
	}).Error; err != nil {
		t.Fatal(err)
	}
	project := model.Project{WorkspaceID: workspace.ID}
	if err := DB.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	if err := DB.Create(&model.SystemConfiguration{
		Active:             true,
		MigrationAllowlist: pq.Int64Array{int64(workspace.ID)},
	}).Error; err != nil {
		t.Fatal(err)
	}

	return allowlistedLoginFixture{workspace: workspace, admin: admin, project: project}
}

func authenticatedRequest(body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/private", strings.NewReader(body))
	req.Header.Set(tokenCookieName, "pre-existing-session-token")
	return req
}

func assertMigrationBlocked(t *testing.T, rec *httptest.ResponseRecorder, nextCalled bool) {
	t.Helper()

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
	if nextCalled {
		t.Fatal("the GraphQL handler must not be reached")
	}
	if !strings.Contains(rec.Body.String(), "MIGRATION_BLOCKED") {
		t.Fatalf("expected a migration-blocked response, got %q", rec.Body.String())
	}
}

func TestPrivateMiddlewareDeniesEveryUserSession(t *testing.T) {
	util.RunTestWithDBWipe(t, DB, func(t *testing.T) {
		fixture := createAllowlistedLoginFixture(t)

		previousAuthClient := AuthClient
		defer func() { AuthClient = previousAuthClient }()
		// No auth-time information is set: this represents any valid
		// pre-existing session, including one authenticated before deployment.
		AuthClient = &fakeAuthClient{uid: *fixture.admin.UID}

		tests := []struct {
			name string
			body string
		}{
			{
				name: "pre-existing session",
				body: `{"operationName":"ExistingSessionQuery"}`,
			},
			{
				name: "migration bypass operation",
				body: `{"operationName":"GetAdmin"}`,
			},
			{
				name: "formerly allowlisted workspace",
				body: fmt.Sprintf(`{"operationName":"GetAdminRole","variables":{"workspace_id":"%d"}}`, fixture.workspace.ID),
			},
			{
				name: "formerly allowlisted project",
				body: fmt.Sprintf(`{"operationName":"GetAdminRoleByProject","variables":{"project_id":"%d"}}`, fixture.project.ID),
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				nextCalled := false
				next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					nextCalled = true
					w.WriteHeader(http.StatusOK)
				})

				rec := httptest.NewRecorder()
				PrivateMiddleware(next).ServeHTTP(rec, authenticatedRequest(tc.body))

				assertMigrationBlocked(t, rec, nextCalled)
			})
		}
	})
}

func assertAuthCookieExpired(t *testing.T, rec *httptest.ResponseRecorder, name string) {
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

func TestPrivateMiddlewareAllowsOAuthLogout(t *testing.T) {
	previousAuthClient := AuthClient
	defer func() { AuthClient = previousAuthClient }()
	AuthClient = &fakeAuthClient{uid: "oauth-user"}

	previousFrontendURI := env.Config.FrontendUri
	env.Config.FrontendUri = "https://app.example.com"
	defer func() { env.Config.FrontendUri = previousFrontendURI }()

	client := &OAuthAuthClient{}
	for _, path := range []string{"/private/oauth/logout", "/oauth/logout"} {
		t.Run(path, func(t *testing.T) {
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				client.handleLogout(w, r)
			})

			req := httptest.NewRequest(http.MethodPost, path, nil)
			req.Header.Set(tokenCookieName, "oauth-session-token")
			rec := httptest.NewRecorder()

			PrivateMiddleware(next).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected logout to reach its handler, got status %d: %s", rec.Code, rec.Body.String())
			}
			if !nextCalled {
				t.Fatal("expected the logout handler to be reached")
			}
			for _, name := range []string{stateCookieName, tokenCookieName, oauthClientIDCookieName} {
				assertAuthCookieExpired(t, rec, name)
			}
		})
	}

	t.Run("non-POST logout remains denied", func(t *testing.T) {
		nextCalled := false
		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		})
		req := httptest.NewRequest(http.MethodGet, "/private/oauth/logout", nil)
		req.Header.Set(tokenCookieName, "oauth-session-token")
		rec := httptest.NewRecorder()

		PrivateMiddleware(next).ServeHTTP(rec, req)

		assertMigrationBlocked(t, rec, nextCalled)
	})

	t.Run("GraphQL remains denied", func(t *testing.T) {
		nextCalled := false
		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		})
		rec := httptest.NewRecorder()

		PrivateMiddleware(next).ServeHTTP(rec, authenticatedRequest(`{"operationName":"GetAdmin"}`))

		assertMigrationBlocked(t, rec, nextCalled)
	})
}

func TestWebsocketInitializationDeniesUserSession(t *testing.T) {
	previousAuthClient := AuthClient
	defer func() { AuthClient = previousAuthClient }()
	AuthClient = &fakeAuthClient{uid: "pre-existing-user"}

	init := WebsocketInitializationFunction()
	_, payload, err := init(context.Background(), transport.InitPayload{"token": "pre-existing-session-token"})
	if err == nil {
		t.Fatal("expected websocket initialization to reject a pre-existing user session")
	}
	if payload == nil {
		t.Fatal("expected the websocket init payload to be returned with the error")
	}
	if !strings.Contains(err.Error(), "migrated to LaunchDarkly") {
		t.Fatalf("expected a migration-blocked websocket error, got %q", err.Error())
	}
}

func TestPasswordLoginIsDeprecated(t *testing.T) {
	client := &PasswordAuthClient{}
	for name, body := range map[string]string{
		"valid credentials": `{"email":"user@example.com","password":"password"}`,
		"malformed request": `{`,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
			rec := httptest.NewRecorder()
			client.handleLogin(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected password login to be forbidden, got status %d", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), loginDeprecatedMessage) {
				t.Fatalf("expected deprecation message, got %q", rec.Body.String())
			}
		})
	}
}

func TestOAuthLoginIsDeprecated(t *testing.T) {
	client := &OAuthAuthClient{}
	for name, handler := range map[string]http.HandlerFunc{
		"redirect": client.handleRedirect,
		"callback": client.handleOAuth2Callback,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/oauth/login", nil)
			rec := httptest.NewRecorder()
			handler(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected OAuth login to be forbidden, got status %d", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), loginDeprecatedMessage) {
				t.Fatalf("expected deprecation message, got %q", rec.Body.String())
			}
		})
	}
}

func TestValidateTokenIsDeprecated(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"password": (&PasswordAuthClient{}).validateToken,
		"oauth":    (&OAuthAuthClient{}).validateToken,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/validate-token", nil)
			rec := httptest.NewRecorder()
			handler(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected token validation to be forbidden, got status %d", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), loginDeprecatedMessage) {
				t.Fatalf("expected deprecation message, got %q", rec.Body.String())
			}
		})
	}
}

func TestPrivateMiddlewarePreservesSimpleDemoAuth(t *testing.T) {
	previousAuthClient := AuthClient
	defer func() { AuthClient = previousAuthClient }()
	AuthClient = &SimpleAuthClient{}

	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	PrivateMiddleware(next).ServeHTTP(rec, authenticatedRequest(`{"operationName":"DemoQuery"}`))

	if rec.Code != http.StatusOK || !nextCalled {
		t.Fatalf("expected simple/demo authentication to keep working, got status %d", rec.Code)
	}
}

func TestPrivateMiddlewarePreservesAPIKeyAccess(t *testing.T) {
	previousHandler := workspaceTokenHandler
	defer func() { workspaceTokenHandler = previousHandler }()

	workspaceID := 1
	workspaceTokenHandler = func(_ context.Context, _ string) (*int, error) {
		return &workspaceID, nil
	}

	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/private", strings.NewReader(`{"operationName":"APIKeyQuery"}`))
	req.Header.Set("ApiKey", "test-api-key")
	rec := httptest.NewRecorder()

	PrivateMiddleware(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !nextCalled {
		t.Fatalf("expected API-key authentication to keep working, got status %d", rec.Code)
	}
}

func TestPrivateMiddlewarePreservesSourcemapTokenAccess(t *testing.T) {
	previousHandler := workspaceTokenHandler
	defer func() { workspaceTokenHandler = previousHandler }()

	workspaceID := 1
	workspaceTokenHandler = func(_ context.Context, _ string) (*int, error) {
		return &workspaceID, nil
	}

	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(
		http.MethodPost,
		"/private",
		strings.NewReader(`{"variables":{"api_key":"test-sourcemap-token"}}`),
	)
	rec := httptest.NewRecorder()

	PrivateMiddleware(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !nextCalled {
		t.Fatalf("expected sourcemap-token authentication to keep working, got status %d", rec.Code)
	}
}

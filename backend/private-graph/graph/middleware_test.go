package graph

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"firebase.google.com/go/auth"
	"github.com/go-chi/chi"
	"github.com/highlight-run/highlight/backend/model"
	"github.com/highlight-run/highlight/backend/util"
	"github.com/lib/pq"
	"github.com/openlyinc/pointy"
)

func TestIsNewLogin(t *testing.T) {
	existingSession := context.WithValue(
		context.Background(),
		model.ContextKeys.AuthTime,
		loginsDeprecatedAt.Add(-time.Hour).Unix(),
	)
	if isNewLogin(existingSession) {
		t.Fatal("a session authenticated before the deprecation must be treated as an existing session")
	}

	newLogin := context.WithValue(
		context.Background(),
		model.ContextKeys.AuthTime,
		loginsDeprecatedAt.Add(time.Hour).Unix(),
	)
	if !isNewLogin(newLogin) {
		t.Fatal("a session authenticated after the deprecation must be treated as a new login")
	}

	atDeprecation := context.WithValue(
		context.Background(),
		model.ContextKeys.AuthTime,
		loginsDeprecatedAt.Unix(),
	)
	if !isNewLogin(atDeprecation) {
		t.Fatal("a session authenticated at the deprecation time must be treated as a new login")
	}

	if isNewLogin(context.Background()) {
		t.Fatal("requests without an auth time must keep the existing behavior")
	}
}

func TestMigrationAllowlistDoesNotExemptNewLogins(t *testing.T) {
	util.RunTestWithDBWipe(t, DB, func(t *testing.T) {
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

		baseCtx := context.WithValue(context.Background(), model.ContextKeys.UID, *admin.UID)
		existingSession := context.WithValue(
			baseCtx,
			model.ContextKeys.AuthTime,
			loginsDeprecatedAt.Add(-time.Hour).Unix(),
		)
		if !isUserInAllowedWorkspace(existingSession, *admin.UID) {
			t.Fatal("an existing session in an allowlisted workspace should keep access")
		}
		if !isWorkspaceInAllowlist(existingSession, strconv.Itoa(workspace.ID)) {
			t.Fatal("an existing session should still see the allowlisted workspace")
		}
		if !isProjectInAllowedWorkspace(existingSession, strconv.Itoa(project.ID)) {
			t.Fatal("an existing session should still see a project in the allowlisted workspace")
		}

		newLogin := context.WithValue(
			baseCtx,
			model.ContextKeys.AuthTime,
			loginsDeprecatedAt.Add(time.Hour).Unix(),
		)
		if isUserInAllowedWorkspace(newLogin, *admin.UID) {
			t.Fatal("a new login must not be exempt because its workspace is allowlisted")
		}
		if isWorkspaceInAllowlist(newLogin, strconv.Itoa(workspace.ID)) {
			t.Fatal("a formerly allowlisted workspace must not be exempt for a new login")
		}
		if isProjectInAllowedWorkspace(newLogin, strconv.Itoa(project.ID)) {
			t.Fatal("a project in a formerly allowlisted workspace must not be exempt for a new login")
		}
	})
}

type fakeAuthClient struct {
	uid      string
	authTime int64
}

func (f *fakeAuthClient) updateContextWithAuthenticatedUser(ctx context.Context, _ http.ResponseWriter, _ *http.Request, _ string) (context.Context, error) {
	ctx = context.WithValue(ctx, model.ContextKeys.UID, f.uid)
	ctx = context.WithValue(ctx, model.ContextKeys.AuthTime, f.authTime)
	return ctx, nil
}

func (f *fakeAuthClient) GetUser(_ context.Context, _ string) (*auth.UserRecord, error) {
	return nil, nil
}

func (f *fakeAuthClient) SetupListeners(_ chi.Router) {}

func TestPrivateMiddlewareBlocksNewLoginForAllowlistedWorkspace(t *testing.T) {
	util.RunTestWithDBWipe(t, DB, func(t *testing.T) {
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
		if err := DB.Create(&model.SystemConfiguration{
			Active:             true,
			MigrationAllowlist: pq.Int64Array{int64(workspace.ID)},
		}).Error; err != nil {
			t.Fatal(err)
		}

		previousAuthClient := AuthClient
		defer func() { AuthClient = previousAuthClient }()
		AuthClient = &fakeAuthClient{
			uid:      *admin.UID,
			authTime: loginsDeprecatedAt.Add(time.Hour).Unix(),
		}

		nextCalled := false
		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodPost, "/private", strings.NewReader(`{"operationName":"GetAdmin"}`))
		req.Header.Set(tokenCookieName, "test-token")
		rec := httptest.NewRecorder()
		PrivateMiddleware(next).ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected a new login for a formerly allowlisted workspace to be blocked, got status %d", rec.Code)
		}
		if nextCalled {
			t.Fatal("the GraphQL handler must not be reached for a new login")
		}
	})
}

func TestPrivateMiddlewareAllowsExistingSessionForAllowlistedWorkspace(t *testing.T) {
	util.RunTestWithDBWipe(t, DB, func(t *testing.T) {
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
		if err := DB.Create(&model.SystemConfiguration{
			Active:             true,
			MigrationAllowlist: pq.Int64Array{int64(workspace.ID)},
		}).Error; err != nil {
			t.Fatal(err)
		}

		previousAuthClient := AuthClient
		defer func() { AuthClient = previousAuthClient }()
		AuthClient = &fakeAuthClient{
			uid:      *admin.UID,
			authTime: loginsDeprecatedAt.Add(-time.Hour).Unix(),
		}

		nextCalled := false
		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodPost, "/private", strings.NewReader(`{"operationName":"ExistingSessionQuery"}`))
		req.Header.Set(tokenCookieName, "test-token")
		rec := httptest.NewRecorder()
		PrivateMiddleware(next).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected an existing session in an allowlisted workspace to keep access, got status %d", rec.Code)
		}
		if !nextCalled {
			t.Fatal("the GraphQL handler should be reached for an existing session")
		}
	})
}

func TestPasswordLoginIsDeprecated(t *testing.T) {
	if !loginsDeprecated() {
		t.Skip("login deprecation is not active yet")
	}

	client := &PasswordAuthClient{}
	req := httptest.NewRequest(
		http.MethodPost,
		"/login",
		strings.NewReader(`{"email":"user@example.com","password":"password"}`),
	)
	rec := httptest.NewRecorder()
	client.handleLogin(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected password login to be forbidden, got status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), loginDeprecatedMessage) {
		t.Fatalf("expected deprecation message, got %q", rec.Body.String())
	}
}

func TestOAuthLoginIsDeprecated(t *testing.T) {
	if !loginsDeprecated() {
		t.Skip("login deprecation is not active yet")
	}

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

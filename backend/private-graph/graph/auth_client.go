package graph

import (
	"context"
	firebase "firebase.google.com/go"
	"firebase.google.com/go/auth"
	"fmt"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-chi/chi"
	"github.com/golang-jwt/jwt/v4"
	"github.com/highlight-run/highlight/backend/env"
	"github.com/highlight-run/highlight/backend/model"
	"github.com/highlight-run/highlight/backend/store"
	"github.com/highlight-run/highlight/backend/util"
	e "github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/sendgrid/sendgrid-go/helpers/mail"
	log "github.com/sirupsen/logrus"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	oauthClientIDCookieName = "highlight_oauth_client_id"
)

type Client interface {
	updateContextWithAuthenticatedUser(ctx context.Context, w http.ResponseWriter, r *http.Request, token string) (context.Context, error)
	GetUser(ctx context.Context, uid string) (*auth.UserRecord, error)
	SetupListeners(r chi.Router)
}

type SimpleAuthClient struct{}

type PasswordAuthClient struct{}

type FirebaseAuthClient struct {
	authClient *auth.Client
	store      *store.Store
}
type OAuthClient struct {
	domains      []string
	oidcProvider *oidc.Provider
}

type OAuthAuthClient struct {
	store            *store.Store
	oauthClientsByID map[string]*OAuthClient
}

type CloudAuthClient struct {
	firebaseClient *FirebaseAuthClient
	oauthClient    *OAuthAuthClient
}

func (c *CloudAuthClient) GetUser(ctx context.Context, uid string) (*auth.UserRecord, error) {
	// sso user
	clientID, ok := ctx.Value(model.ContextKeys.SSOClientID).(string)
	if ok && clientID != "" {
		log.WithContext(ctx).WithField("clientID", clientID).WithField("uid", uid).Debug("getting oauth user")
		return c.oauthClient.GetUser(ctx, uid)
	}
	log.WithContext(ctx).WithField("uid", uid).Debug("getting firebase user")
	return c.firebaseClient.GetUser(ctx, uid)
}

func (c *CloudAuthClient) SetupListeners(r chi.Router) {
	c.firebaseClient.SetupListeners(r)
	c.oauthClient.SetupListeners(r)
}

func (c *CloudAuthClient) updateContextWithAuthenticatedUser(ctx context.Context, w http.ResponseWriter, r *http.Request, token string) (context.Context, error) {
	// sso user
	if clientID := extractClientID(r); clientID != "" {
		log.WithContext(ctx).WithField("clientID", clientID).WithField("token", token).Debug("updateContextWithAuthenticatedUser oauth context")
		return c.oauthClient.updateContextWithAuthenticatedUser(ctx, w, r, token)
	}
	log.WithContext(ctx).WithField("token", token).Debug("updateContextWithAuthenticatedUser firebase context")
	return c.firebaseClient.updateContextWithAuthenticatedUser(ctx, w, r, token)
}

func NewCloudAuthClient(ctx context.Context, store *store.Store) (*CloudAuthClient, error) {
	log.WithContext(ctx).Info("configuring cloud auth client")
	oauthClient, err := NewOAuthClient(ctx, store)
	if err != nil {
		return nil, err
	}
	return &CloudAuthClient{
		firebaseClient: NewFirebaseClient(ctx, store),
		oauthClient:    oauthClient,
	}, nil
}

func (c *PasswordAuthClient) GetUser(_ context.Context, uid string) (*auth.UserRecord, error) {
	return &auth.UserRecord{
		UserInfo:      GetPasswordAuthUser(uid),
		EmailVerified: true,
	}, nil
}

func (c *PasswordAuthClient) validateToken(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, loginDeprecatedMessage, http.StatusForbidden)
}

func (c *PasswordAuthClient) SetupListeners(r chi.Router) {
	log.WithContext(context.Background()).Info("configuring password server listeners")
	r.Post("/login", c.handleLogin)
	r.Get("/validate-token", c.validateToken)
}

func (c *PasswordAuthClient) handleLogin(w http.ResponseWriter, req *http.Request) {
	if _, err := c.performLogin(req.Context(), LoginCredentials{}); err != nil {
		log.WithContext(req.Context()).WithError(err).Error("failed to validate login")
		http.Error(w, loginDeprecatedMessage, http.StatusForbidden)
		return
	}
	http.Error(w, loginError, http.StatusInternalServerError)
}

func (c *PasswordAuthClient) performLogin(_ context.Context, _ LoginCredentials) (map[string]interface{}, error) {
	return nil, e.New(loginDeprecatedError)
}

func (c *PasswordAuthClient) updateContextWithAuthenticatedUser(ctx context.Context, w http.ResponseWriter, r *http.Request, token string) (context.Context, error) {
	return updateContextWithJWTToken(ctx, token)
}

func (c *SimpleAuthClient) GetUser(_ context.Context, uid string) (*auth.UserRecord, error) {
	return &auth.UserRecord{
		UserInfo:      GetPasswordAuthUser(uid),
		EmailVerified: true,
	}, nil
}

func (c *SimpleAuthClient) SetupListeners(_ chi.Router) {}

func (c *SimpleAuthClient) updateContextWithAuthenticatedUser(ctx context.Context, w http.ResponseWriter, r *http.Request, token string) (context.Context, error) {
	ctx = context.WithValue(ctx, model.ContextKeys.UID, "demo@example.com")
	ctx = context.WithValue(ctx, model.ContextKeys.Email, "demo@example.com")
	return ctx, nil
}

func (c *FirebaseAuthClient) GetUser(ctx context.Context, uid string) (*auth.UserRecord, error) {
	return c.authClient.GetUser(ctx, uid)
}

func (c *FirebaseAuthClient) SetupListeners(_ chi.Router) {}

func (c *FirebaseAuthClient) updateContextWithAuthenticatedUser(ctx context.Context, w http.ResponseWriter, r *http.Request, token string) (context.Context, error) {
	var uid string
	email := ""
	if token != "" {
		t, err := c.authClient.VerifyIDToken(ctx, token)
		if err != nil {
			return ctx, e.Wrap(err, "invalid id token")
		}
		uid = t.UID
		if userRecord, err := c.authClient.GetUser(ctx, uid); err == nil {
			email = userRecord.Email

			// This is to prevent attackers from impersonating Highlight staff.
			_, isAdmin := lo.Find(HighlightAdminEmailDomains, func(domain string) bool { return strings.Contains(email, domain) })
			if isAdmin && !userRecord.EmailVerified {
				email = ""
			}
		}
	}
	ctx = context.WithValue(ctx, model.ContextKeys.UID, uid)
	ctx = context.WithValue(ctx, model.ContextKeys.Email, email)

	// Update admin last activity
	if uid != "" {
		if err := UpdateAdminLastActivityDB(ctx, c.store.DB, uid); err != nil {
			log.WithContext(ctx).WithError(err).Warn("failed to update admin last activity")
		}
	}

	return ctx, nil
}

func (c *OAuthAuthClient) getOIDCProvider(r *http.Request) (*oidc.Provider, error) {
	span, ctx := util.StartSpanFromContext(r.Context(), "auth.oauth.getOIDCProvider")
	defer span.Finish()

	clientID := extractClientID(r)
	client := c.oauthClientsByID[clientID]
	if client == nil {
		log.WithContext(ctx).WithField("clientID", clientID).Error("no oauth client found for OIDC provider")
		return nil, e.New(oauthError)
	}
	return client.oidcProvider, nil
}

func (c *OAuthAuthClient) GetUser(ctx context.Context, uid string) (*auth.UserRecord, error) {
	userInfo, err := c.getUser(ctx, uid)
	if err != nil {
		return nil, err
	}

	return userInfo, nil
}

func (c *OAuthAuthClient) SetupListeners(r chi.Router) {
	log.WithContext(context.Background()).Info("configuring oauth server listeners")
	r.Route("/", func(r chi.Router) {
		r.Get("/oauth/login", c.handleRedirect)
		r.Post("/oauth/logout", c.handleLogout)
		r.Get("/oauth/callback", c.handleOAuth2Callback)
		r.Get("/validate-token", c.validateToken)
	})
}

func (c *OAuthAuthClient) setCallbackCookie(w http.ResponseWriter, r *http.Request, name, value string) {
	span, ctx := util.StartSpanFromContext(r.Context(), "auth.oauth.setCallbackCookie")
	defer span.Finish()

	domain, err := env.GetFrontendCookieDomain()
	if err != nil {
		log.WithContext(ctx).WithError(err).Error("error getting frontend domain")
	}
	cookie := &http.Cookie{
		Domain:   domain,
		Path:     "/",
		Name:     name,
		Value:    value,
		MaxAge:   int(loginExpiry.Seconds()),
		Expires:  time.Now().Add(loginExpiry),
		Secure:   r.TLS != nil,
		HttpOnly: name != oauthClientIDCookieName,
	}
	if value == "" {
		cookie.Expires = time.Unix(0, 0)
		cookie.MaxAge = -1
	}
	http.SetCookie(w, cookie)
}

func (c *OAuthAuthClient) validateToken(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, loginDeprecatedMessage, http.StatusForbidden)
}

func (c *OAuthAuthClient) handleRedirect(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, loginDeprecatedMessage, http.StatusForbidden)
}

func (c *OAuthAuthClient) handleLogout(w http.ResponseWriter, req *http.Request) {
	span, _ := util.StartSpanFromContext(req.Context(), "auth.oauth.handleLogout")
	defer span.Finish()

	if w != nil && req != nil {
		c.setCallbackCookie(w, req, stateCookieName, "")
		c.setCallbackCookie(w, req, tokenCookieName, "")
		c.setCallbackCookie(w, req, oauthClientIDCookieName, "")
		w.WriteHeader(http.StatusOK)
	}
}

func (c *OAuthAuthClient) handleOAuth2Callback(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, loginDeprecatedMessage, http.StatusForbidden)
}

func (c *OAuthAuthClient) updateContextWithAuthenticatedUser(ctx context.Context, w http.ResponseWriter, req *http.Request, token string) (context.Context, error) {
	span, ctx := util.StartSpanFromContext(ctx, "auth.oauth.updateContextWithAuthenticatedUser")
	span.SetAttribute("token", token)
	defer span.Finish()

	// Parse and verify ID Token payload.
	clientID := extractClientID(req)
	span.SetAttribute("clientID", clientID)
	prov, err := c.getOIDCProvider(req)
	if err != nil {
		log.WithContext(req.Context()).WithError(err).Error("error getting oidc provider")
		return ctx, e.New("error getting oidc provider")
	}

	verifier := prov.Verifier(&oidc.Config{ClientID: clientID})
	idToken, err := verifier.Verify(ctx, token)
	if err != nil {
		log.WithContext(ctx).WithField("token", token).WithError(err).Info("invalid user token")
		c.handleLogout(w, req)
		return ctx, e.New("invalid user token")
	}

	// Extract claims
	var claims oidc.UserInfo
	if err := idToken.Claims(&claims); err != nil {
		log.WithContext(ctx).WithField("token", token).WithError(err).Info("invalid user claim")
		c.handleLogout(w, req)
		return ctx, e.New("invalid user claim")
	}

	// check that the oidc email domain matches allowed domains
	_, err = mail.ParseEmail(claims.Email)
	if err != nil {
		return ctx, err
	}
	parts := strings.Split(claims.Email, "@")
	domain := parts[1]

	var validated bool
	var domains = lo.Flatten(lo.Map(lo.Values(c.oauthClientsByID), func(item *OAuthClient, _ int) []string {
		return item.domains
	}))
	for _, dom := range domains {
		if dom == domain {
			validated = true
			break
		}
		if patt, err := regexp.Compile(dom); err == nil && patt.MatchString(domain) {
			validated = true
			break
		}
	}
	if !validated {
		msg := fmt.Sprintf("user email %s does not match allowed domains", claims.Email)
		log.WithContext(ctx).WithField("allowed_domains", domains).Error(msg)
		return ctx, e.New(msg)
	}

	ctx = context.WithValue(ctx, model.ContextKeys.UID, claims.Subject)
	ctx = context.WithValue(ctx, model.ContextKeys.Email, claims.Email)
	ctx = context.WithValue(ctx, model.ContextKeys.SSOClientID, clientID)

	// Update admin last activity
	if err := UpdateAdminLastActivityDB(ctx, c.store.DB, claims.Subject); err != nil {
		log.WithContext(ctx).WithError(err).Warn("failed to update admin last activity")
	}

	return ctx, nil
}

func (c *OAuthAuthClient) getUser(ctx context.Context, uid string) (*auth.UserRecord, error) {
	span, ctx := util.StartSpanFromContext(ctx, "auth.oauth.getUser")
	defer span.Finish()

	var userInfo auth.UserRecord
	if err := c.store.Redis.Cache.Get(ctx, fmt.Sprintf(`user-%s`, uid), &userInfo); err != nil {
		log.WithContext(ctx).WithError(err).Error("cannot get user from OAuth")
		return nil, err
	}
	return &userInfo, nil
}

func NewFirebaseClient(ctx context.Context, store *store.Store) *FirebaseAuthClient {
	secret := env.Config.AuthFirebaseSecret
	creds, err := google.CredentialsFromJSON(ctx, []byte(secret),
		"https://www.googleapis.com/auth/firebase",
		"https://www.googleapis.com/auth/identitytoolkit",
		"https://www.googleapis.com/auth/userinfo.email")
	if err != nil {
		log.WithContext(ctx).Errorf("error converting credentials from json: %v", err)
		return nil
	}
	app, err := firebase.NewApp(ctx, nil, option.WithCredentials(creds))
	if err != nil {
		log.WithContext(ctx).Errorf("error initializing firebase app: %v", err)
		return nil
	}
	// create a client to communicate with firebase project
	var client *auth.Client
	if client, err = app.Auth(ctx); err != nil {
		log.WithContext(ctx).Errorf("error creating firebase client: %v", err)
		return nil
	}
	return &FirebaseAuthClient{authClient: client, store: store}
}

func NewOAuthClient(ctx context.Context, store *store.Store) (*OAuthAuthClient, error) {
	// load sso clients. private graph must be reloaded when new clients are added
	ssoClients, err := store.GetSSOClients(ctx)
	if err != nil {
		log.WithContext(ctx).WithError(err).Error("failed to load sso clients")
		return nil, err
	}

	oauthClientsByID := make(map[string]*OAuthClient)
	for _, ssoClient := range ssoClients {
		log.WithContext(ctx).WithField("clientID", ssoClient.ClientID).Info("setting up oauth client")
		provider, err := oidc.NewProvider(ctx, ssoClient.ProviderURL)
		if err != nil {
			log.WithContext(ctx).WithError(err).Fatalf("failed to connect to oauth oidc provider")
		}

		if _, ok := oauthClientsByID[ssoClient.ClientID]; ok {
			oauthClientsByID[ssoClient.ClientID].domains = append(oauthClientsByID[ssoClient.ClientID].domains, ssoClient.Domain)
		} else {
			oauthClientsByID[ssoClient.ClientID] = &OAuthClient{
				domains:      []string{ssoClient.Domain},
				oidcProvider: provider,
			}
		}
	}

	return &OAuthAuthClient{store: store, oauthClientsByID: oauthClientsByID}, nil
}

func authenticateToken(ctx context.Context, tokenString string) (jwt.MapClaims, error) {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		return []byte(JwtAccessSecret), nil
	})
	if err != nil {
		return claims, e.Wrap(err, "invalid id token")
	}

	exp, ok := claims["exp"]
	if !ok {
		return claims, e.Wrap(err, "invalid exp claim")
	}

	expClaim := int64(exp.(float64))
	if time.Now().After(time.Unix(expClaim, 0)) {
		log.WithContext(ctx).WithField("token", tokenString).Info("expired user token")
		return nil, nil
	}

	return claims, nil
}

func updateContextWithJWTToken(ctx context.Context, token string) (context.Context, error) {
	var uid string
	email := ""

	if token != "" {
		claims, err := authenticateToken(ctx, token)
		if err != nil {
			return ctx, err
		}
		if claims == nil {
			return ctx, nil
		}

		email = claims["email"].(string)
		uid = claims["uid"].(string)
	}

	ctx = context.WithValue(ctx, model.ContextKeys.UID, uid)
	ctx = context.WithValue(ctx, model.ContextKeys.Email, email)
	return ctx, nil
}

func extractClientID(r *http.Request) string {
	if r == nil {
		return ""
	}

	cookie, err := r.Cookie(oauthClientIDCookieName)
	if err == nil && cookie != nil && cookie.Value != "" {
		return cookie.Value
	}

	return ""
}

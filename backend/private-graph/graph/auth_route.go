package graph

import (
	"firebase.google.com/go/auth"
	"time"
)

type LoginCredentials struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

const (
	stateCookieName        = "state"
	tokenCookieName        = "token"
	loginExpiry            = time.Hour * 24 * 7
	loginError             = "invalid email/password provided"
	loginDeprecatedMessage = "Highlight is deprecated. Please use LaunchDarkly instead."
	loginDeprecatedError   = loginDeprecatedMessage
	oauthError             = "oauth2 login failed"
)

func GetPasswordAuthUser(email string) *auth.UserInfo {
	return &auth.UserInfo{
		DisplayName: email,
		UID:         email,
		Email:       email,
		PhoneNumber: "+14081234567",
		PhotoURL:    "https://picsum.photos/200",
		ProviderID:  "",
	}
}

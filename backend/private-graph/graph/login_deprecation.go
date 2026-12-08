package graph

import (
	"context"
	"time"

	"github.com/highlight-run/highlight/backend/model"
)

const (
	// loginDeprecatedMessage is returned by the authentication endpoints when a
	// new login is attempted after logins have been deprecated.
	loginDeprecatedMessage = "Highlight is deprecated. Please use LaunchDarkly instead."
)

// loginsDeprecatedAt is the instant at which new logins were disabled.
//
// Sessions authenticated before this time are existing sessions and keep the
// behavior they had before the deprecation (including the migration allowlist
// exemptions). Sessions authenticated after this time are new logins and are
// always rejected, even when the user belongs to an allowlisted workspace.
var loginsDeprecatedAt = time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC)

// isNewLogin reports whether the request belongs to a session that was
// authenticated on or after logins were deprecated.
func isNewLogin(ctx context.Context) bool {
	authTime, ok := ctx.Value(model.ContextKeys.AuthTime).(int64)
	if !ok || authTime == 0 {
		return false
	}
	return authTime >= loginsDeprecatedAt.Unix()
}

// loginsDeprecated reports whether new logins are currently disabled.
func loginsDeprecated() bool {
	return !time.Now().Before(loginsDeprecatedAt)
}

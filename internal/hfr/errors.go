package hfr

import (
	"errors"
	"fmt"
)

// HfrError represents a forum-specific error
type HfrError struct {
	Code    string // "auth", "flood", "rights", "locked", "hash", "parse"
	Message string
}

func (e *HfrError) Error() string {
	return fmt.Sprintf("hfr [%s]: %s", e.Code, e.Message)
}

var (
	ErrNotAuthenticated    = &HfrError{Code: "auth", Message: "not authenticated"}
	ErrNoCredentials       = &HfrError{Code: "auth", Message: "credentials required: set login/passwd in hfr.conf or ~/.config/hfr/config, or HFR_LOGIN/HFR_PASSWD env vars"}
	ErrInvalidCreds        = &HfrError{Code: "auth", Message: "invalid credentials"}
	ErrSessionExpired      = &HfrError{Code: "auth", Message: "session expired"}
	ErrLoginRefused        = &HfrError{Code: "auth", Message: "login refused by HFR: md_user cookie not set"}
	ErrNoHashCheck         = &HfrError{Code: "hash", Message: "could not extract hash_check"}
	ErrHashRejected        = &HfrError{Code: "hash", Message: "HFR rejected hash_check, nothing was written"}
	ErrFloodLimit          = &HfrError{Code: "flood", Message: "flood limit reached"}
	ErrNoRights            = &HfrError{Code: "rights", Message: "no rights to edit this message"}
	ErrTopicLocked         = &HfrError{Code: "locked", Message: "topic is locked"}
	ErrNoExpectedAccount   = &HfrError{Code: "identity", Message: "write refused: no expected account configured (set HFR_EXPECT_LOGIN / --pseudo, or HFR_ALLOW_UNGUARDED_WRITES=1)"}
	ErrCloudflareChallenge = &HfrError{Code: "cloudflare", Message: "blocked by a Cloudflare challenge (see HFR_BROWSER_PROFILE)"}
)

// IsLoginRefusal reports whether HFR itself turned a login down, as opposed to a
// network or server failure: sending the same credentials again is pointless.
func IsLoginRefusal(err error) bool {
	return errors.Is(err, ErrInvalidCreds) || errors.Is(err, ErrLoginRefused)
}

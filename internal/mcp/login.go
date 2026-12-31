package mcp

import (
	"errors"
	"sync"

	"github.com/ForumHFR/hfr-mcp/internal/hfr"
)

// LoginFunc is called before each tool to ensure the client is logged in
type LoginFunc func() error

// LazyLogin runs login on the first call only. A failure is tried again on the
// next call, unless HFR rejected the credentials.
func LazyLogin(login func() error) LoginFunc {
	var mu sync.Mutex
	var done bool
	var err error
	return func() error {
		mu.Lock()
		defer mu.Unlock()
		if !done {
			err = login()
			done = err == nil || errors.Is(err, hfr.ErrInvalidCreds)
		}
		return err
	}
}

// loginForRead logs in when credentials are configured; without them, reads
// are anonymous.
func loginForRead(login LoginFunc) error {
	if err := login(); !errors.Is(err, hfr.ErrNoCredentials) {
		return err
	}
	return nil
}

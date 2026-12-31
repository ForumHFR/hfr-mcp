package mcp

import (
	"errors"
	"testing"

	"github.com/ForumHFR/hfr-mcp/internal/hfr"
)

func TestLazyLogin(t *testing.T) {
	network := errors.New("network down")
	tests := map[string]struct {
		results []error // one per real login attempt
		calls   int
		want    error // error of the last call
	}{
		"logs in once":                        {[]error{nil}, 3, nil},
		"retries after a transient failure":   {[]error{network, nil}, 3, nil},
		"does not retry rejected credentials": {[]error{hfr.ErrInvalidCreds}, 3, hfr.ErrInvalidCreds},
		"does not retry an unknown refusal":   {[]error{hfr.ErrLoginRefused}, 3, hfr.ErrLoginRefused},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			attempts := 0
			login := LazyLogin(func() error {
				if attempts >= len(tc.results) {
					t.Fatal("too many login attempts")
				}
				attempts++
				return tc.results[attempts-1]
			})
			var err error
			for range tc.calls {
				err = login()
			}
			if !errors.Is(err, tc.want) || attempts != len(tc.results) {
				t.Fatalf("err = %v after %d attempts", err, attempts)
			}
		})
	}
}

func TestLoginForRead(t *testing.T) {
	if err := loginForRead(func() error { return hfr.ErrNoCredentials }); err != nil {
		t.Fatalf("anonymous read refused: %v", err)
	}
	if err := loginForRead(func() error { return hfr.ErrInvalidCreds }); !errors.Is(err, hfr.ErrInvalidCreds) {
		t.Fatalf("err = %v, want ErrInvalidCreds", err)
	}
}

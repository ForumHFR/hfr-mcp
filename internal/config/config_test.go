package config

import (
	"os"
	"testing"
)

func TestLoadIdentityEnv(t *testing.T) {
	t.Setenv("HFR_LOGIN", "xatelitte")
	t.Setenv("HFR_PASSWD", "pw")
	t.Setenv("HFR_EXPECT_LOGIN", "xatelitte")
	t.Setenv("HFR_ALLOW_UNGUARDED_WRITES", "1")
	cfg := Load()
	if cfg.ExpectLogin != "xatelitte" {
		t.Fatalf("ExpectLogin = %q", cfg.ExpectLogin)
	}
	if !cfg.AllowUnguarded {
		t.Fatal("AllowUnguarded should be true")
	}
}

func TestLoadBrowserProfile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("HFR_BROWSER_PROFILE", "")
	if got := Load().BrowserProfile; got != "" {
		t.Fatalf("default BrowserProfile = %q", got)
	}
	if err := os.WriteFile("hfr.conf", []byte("browser_profile=chrome\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Load().BrowserProfile; got != "chrome" {
		t.Fatalf("BrowserProfile from file = %q", got)
	}
	t.Setenv("HFR_BROWSER_PROFILE", "other")
	if got := Load().BrowserProfile; got != "other" {
		t.Fatalf("BrowserProfile from env = %q", got)
	}
}

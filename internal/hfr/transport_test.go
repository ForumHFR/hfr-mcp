package hfr

import (
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// newBrowserClient points a browser-profile Client at a test server.
func newBrowserClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	c := newTestClient(baseURL)
	if err := c.SetBrowserProfile("chrome"); err != nil {
		t.Fatalf("SetBrowserProfile: %v", err)
	}
	return c
}

// headerServer records the headers of the last request it served.
func headerServer(t *testing.T, got *http.Header) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = r.Header.Clone()
		_, _ = w.Write([]byte("<html><body>ok</body></html>"))
	}))
}

func TestDefaultClientIdentifiesItself(t *testing.T) {
	var got http.Header
	srv := headerServer(t, &got)
	defer srv.Close()

	c := newTestClient(srv.URL)
	if err := c.SetBrowserProfile(""); err != nil {
		t.Fatalf("SetBrowserProfile: %v", err)
	}
	if _, err := c.doGet(srv.URL); err != nil {
		t.Fatalf("doGet: %v", err)
	}
	if ua := got.Get("User-Agent"); ua != "hfr-mcp/"+Version {
		t.Fatalf("User-Agent = %q", ua)
	}
}

func TestBrowserProfileSendsChromeHeaders(t *testing.T) {
	var got http.Header
	srv := headerServer(t, &got)
	defer srv.Close()

	if _, err := newBrowserClient(t, srv.URL).doGet(srv.URL); err != nil {
		t.Fatalf("doGet: %v", err)
	}
	// Chrome's User-Agent, still naming the real client at the end.
	ua := got.Values("User-Agent")
	if len(ua) != 1 || !strings.Contains(ua[0], "Chrome/") || !strings.HasSuffix(ua[0], " hfr-mcp/"+Version) {
		t.Fatalf("User-Agent = %q, want a single Chrome UA ending in hfr-mcp/%s", ua, Version)
	}
	if !strings.HasPrefix(got.Get("Accept"), "text/html") || got.Get("Accept-Language") == "" {
		t.Fatalf("Accept = %q, Accept-Language = %q", got.Get("Accept"), got.Get("Accept-Language"))
	}
}

func TestBrowserProfileUnknownName(t *testing.T) {
	if err := NewClient().SetBrowserProfile("netscape"); err == nil {
		t.Fatal("expected an error for an unknown profile")
	}
}

func TestBrowserProfilePostsForm(t *testing.T) {
	var body, contentType string
	var length int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body, contentType, length = string(b), r.Header.Get("Content-Type"), r.ContentLength
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := newBrowserClient(t, srv.URL)
	if _, err := c.doPost("/p", url.Values{"content_form": {"é & [b]x[/b]"}}); err != nil {
		t.Fatalf("doPost: %v", err)
	}
	want := url.Values{"content_form": {"é & [b]x[/b]"}}.Encode()
	if body != want || length != int64(len(want)) {
		t.Fatalf("body = %q (length %d), want %q", body, length, want)
	}
	if contentType != "application/x-www-form-urlencoded" {
		t.Fatalf("Content-Type = %q", contentType)
	}
}

// Cookies set on a redirect response must reach the jar and the next hop.
func TestBrowserProfileKeepsCookiesAcrossRedirect(t *testing.T) {
	var got string
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "md_user", Value: "x", Path: "/"})
		http.Redirect(w, r, "/b", http.StatusFound)
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Cookie")
		_, _ = w.Write([]byte("ok"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if _, err := newBrowserClient(t, srv.URL).doGet(srv.URL + "/a"); err != nil {
		t.Fatalf("doGet: %v", err)
	}
	if got != "md_user=x" {
		t.Fatalf("Cookie on second hop = %q", got)
	}
}

func TestBrowserProfileLogin(t *testing.T) {
	srv := loginMux(t, "xatelitte", "1214571", "", true)
	defer srv.Close()
	if err := newBrowserClient(t, srv.URL).Login("xatelitte", "pw"); err != nil {
		t.Fatalf("login: %v", err)
	}
}

func TestBrowserProfileDecodesGzip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			http.Error(w, "gzip not offered", http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		zw := gzip.NewWriter(w)
		_, _ = zw.Write([]byte("<html><body>compressé</body></html>"))
		_ = zw.Close()
	}))
	defer srv.Close()

	doc, err := newBrowserClient(t, srv.URL).doGet(srv.URL)
	if err != nil {
		t.Fatalf("doGet: %v", err)
	}
	if text := doc.Text(); text != "compressé" {
		t.Fatalf("body = %q", text)
	}
}

func TestBrowserProfileHonoursTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	c := newBrowserClient(t, srv.URL)
	c.http.Timeout = 200 * time.Millisecond
	start := time.Now()
	if _, err := c.doGet(srv.URL); err == nil {
		t.Fatal("expected a timeout error")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("timeout ignored, took %s", d)
	}
}

// challengeServer answers like Cloudflare's managed challenge.
func challengeServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("cf-mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<html><head><title>Just a moment...</title></head></html>"))
	}))
}

func TestCloudflareChallengeIsReported(t *testing.T) {
	srv := challengeServer(t)
	defer srv.Close()
	c := newTestClient(srv.URL)

	if _, err := c.ReadTopicPrint(13, 1, 1, 0); !errors.Is(err, ErrCloudflareChallenge) {
		t.Fatalf("read error = %v", err)
	}
	if err := c.Login("xatelitte", "pw"); !errors.Is(err, ErrCloudflareChallenge) {
		t.Fatalf("login error = %v", err)
	}
}

func TestHTTPErrorStatusIsReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).doGet(srv.URL)
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("error = %v, want it to mention 502", err)
	}
}

package hfr

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

// Keep the version in chromeUA in step with chromeProfile.
var chromeProfile = profiles.Chrome_152

const chromeUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/152.0.0.0 Safari/537.36"

// SetBrowserProfile makes requests look like a desktop browser (TLS and HTTP/2
// fingerprint, headers). "" keeps the native Go client; "chrome" is the only
// profile. Init-only, like the other setters.
func (c *Client) SetBrowserProfile(name string) error {
	switch strings.ToLower(name) {
	case "":
		return nil
	case "chrome":
		client, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(),
			tls_client.WithClientProfile(chromeProfile),
			tls_client.WithTimeoutSeconds(int(c.http.Timeout.Seconds())),
			// Redirects and cookies stay with c.http and its jar.
			tls_client.WithNotFollowRedirects(),
		)
		if err != nil {
			return fmt.Errorf("browser profile %q: %w", name, err)
		}
		c.http.Transport = &browserTransport{client: client}
		return nil
	default:
		return fmt.Errorf("unknown browser profile %q (supported: chrome)", name)
	}
}

// browserTransport adapts a tls-client, which has its own HTTP types, to
// http.RoundTripper.
type browserTransport struct{ client tls_client.HttpClient }

// RoundTrip implements http.RoundTripper.
func (t *browserTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body io.Reader
	if req.Body != nil {
		defer req.Body.Close() //nolint:errcheck
		body = req.Body
	}
	out, err := fhttp.NewRequestWithContext(req.Context(), req.Method, req.URL.String(), body)
	if err != nil {
		return nil, err
	}
	out.ContentLength = req.ContentLength
	for name, values := range req.Header {
		for _, v := range values {
			out.Header.Add(name, v)
		}
	}
	// Chrome's User-Agent followed by ours, so HFR can still tell who we are.
	out.Header.Set("User-Agent", strings.TrimSpace(chromeUA+" "+req.Header.Get("User-Agent")))
	out.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	out.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")

	resp, err := t.client.Do(out)
	if err != nil {
		return nil, err
	}
	header := make(http.Header, len(resp.Header))
	for name, values := range resp.Header {
		for _, v := range values {
			header.Add(name, v)
		}
	}
	return &http.Response{
		Status:        resp.Status,
		StatusCode:    resp.StatusCode,
		Proto:         resp.Proto,
		ProtoMajor:    resp.ProtoMajor,
		ProtoMinor:    resp.ProtoMinor,
		Header:        header,
		Body:          resp.Body,
		ContentLength: resp.ContentLength,
		Uncompressed:  resp.Uncompressed,
		Request:       req,
	}, nil
}

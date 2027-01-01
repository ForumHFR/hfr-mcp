package hfr

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	defaultBaseURL = "https://forum.hardware.fr"
	profilePath    = "/user/editprofil.php?config=hardwarefr.inc"
)

// Client handles all interactions with the HFR forum
type Client struct {
	http           *http.Client
	ua             string
	pseudo         string
	hashCheck      string
	password       string // kept to renew a session HFR no longer accepts
	authed         bool
	session        int    // bumped by each successful login
	refused        error  // set when HFR refused to renew the session
	userID         string // resolved numeric HFR user id at login ("" if unknown)
	expectedLogin  string // server-side expected account (HFR_EXPECT_LOGIN)
	allowUnguarded bool   // HFR_ALLOW_UNGUARDED_WRITES opt-out
	baseURL        string // injectable (tests); defaults to defaultBaseURL
	// mu serializes login and the guarded write path (Login / authenticatedPost),
	// and guards the login state above, which a renewed session changes.
	// checkIdentity is called by the holder of mu and must NOT lock it itself.
	// Setters below are init-only (called before the server starts handling calls).
	mu sync.Mutex
}

// NewClient creates a new HFR client with a cookie jar and timeout
func NewClient() *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{
		http: &http.Client{
			Jar:     jar,
			Timeout: 30 * time.Second,
		},
		ua:      "hfr-mcp/" + Version,
		baseURL: defaultBaseURL,
	}
}

// SetExpectedLogin sets the server-side expected account guard.
func (c *Client) SetExpectedLogin(login string) { c.expectedLogin = login }

// SetAllowUnguarded enables writes when no expected account is configured.
func (c *Client) SetAllowUnguarded(b bool) { c.allowUnguarded = b }

// ExpectedLogin returns the configured server-side expected account ("" if none).
func (c *Client) ExpectedLogin() string { return c.expectedLogin }

// GuardActive reports whether writes are guarded. It is inactive only when no
// expected account is set and unguarded writes were explicitly opted into.
func (c *Client) GuardActive() bool { return c.expectedLogin != "" || !c.allowUnguarded }

// Login authenticates with the forum.
// State is mutated only on full success; any failure leaves authed=false.
func (c *Client) Login(pseudo, password string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.login(pseudo, password)
}

// login does the work of Login. The caller holds c.mu.
func (c *Client) login(pseudo, password string) error {
	// Without the jar: HFR rejects a login that carries a dead session.
	bare := &http.Client{Transport: c.http.Transport, Timeout: c.http.Timeout}
	data := url.Values{"pseudo": {pseudo}, "password": {password}}
	doc, cookies, err := c.post(bare, "/login_validation.php?config=hfr.inc", data)
	if errors.Is(err, ErrSessionExpired) {
		return ErrInvalidCreds // the same notice, but no session was sent
	}
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	if strings.Contains(doc.Text(), "Votre mot de passe ou nom d'utilisateur n'est pas valide") {
		return ErrInvalidCreds
	}

	found := false
	for _, cookie := range cookies {
		if cookie.Name == "md_user" && cookie.Value == pseudo {
			found = true
			break
		}
	}
	if !found {
		return ErrLoginRefused
	}
	u, _ := url.Parse(c.baseURL)
	c.http.Jar.SetCookies(u, cookies)

	hash, userID, err := c.fetchProfile()
	if err != nil {
		return err // no state mutated yet
	}

	c.pseudo = pseudo
	c.password = password
	c.hashCheck = hash
	c.userID = userID
	c.authed = true
	c.session++
	return nil
}

// renewSession logs in again after HFR rejected session number seen. It does
// nothing if another call renewed it meanwhile.
func (c *Client) renewSession(seen int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != seen {
		return nil
	}
	if !c.authed {
		return ErrSessionExpired
	}
	return c.loginAgain()
}

// loginAgain renews the session, unless HFR already refused to. The caller
// holds c.mu.
func (c *Client) loginAgain() error {
	if c.refused != nil {
		return c.refused
	}
	err := c.login(c.pseudo, c.password)
	if IsLoginRefusal(err) {
		c.refused = err
	}
	return err
}

// fetchProfile loads the authenticated profile page and extracts the
// anti-CSRF token and (best-effort) the numeric user id.
func (c *Client) fetchProfile() (hash, userID string, err error) {
	doc, err := c.get(c.baseURL + profilePath)
	if err != nil {
		return "", "", fmt.Errorf("profile fetch failed: %w", err)
	}
	hash, ok := doc.Find("input[name=hash_check]").Attr("value")
	if !ok || hash == "" {
		return "", "", ErrNoHashCheck
	}
	return hash, c.parseUserID(doc), nil
}

// parseUserID resolves the numeric user id, cookie first, page fallback.
// Returns "" if it cannot be resolved (guard then refuses id: constraints).
func (c *Client) parseUserID(doc *goquery.Document) string {
	u, _ := url.Parse(c.baseURL)
	for _, ck := range c.http.Jar.Cookies(u) {
		if ck.Name == "md_id" && ck.Value != "" {
			return ck.Value
		}
	}
	// Fallback: a self profile link carrying user=NNNN (adjust to live markup).
	id := ""
	doc.Find(`a[href*="user="]`).EachWithBreak(func(_ int, s *goquery.Selection) bool {
		href, _ := s.Attr("href")
		if i := strings.Index(href, "user="); i >= 0 {
			rest := href[i+len("user="):]
			j := 0
			for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
				j++
			}
			if j > 0 {
				id = rest[:j]
				return false
			}
		}
		return true
	})
	return id
}

// currentIdentity reads the account behind the live session (cookie authority).
// It does not lock c.mu; callers that need atomicity hold it.
func (c *Client) currentIdentity() (Identity, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return Identity{}, err
	}
	pseudo := ""
	for _, ck := range c.http.Jar.Cookies(u) {
		if ck.Name == "md_user" {
			if v, derr := url.QueryUnescape(ck.Value); derr == nil {
				pseudo = v
			} else {
				pseudo = ck.Value
			}
		}
	}
	if pseudo == "" {
		return Identity{}, ErrNotAuthenticated
	}
	// c.userID was resolved for c.pseudo at login and is never refreshed. If the
	// live md_user cookie has drifted to another account, the cached userID is no
	// longer trustworthy — drop it so `id:` constraints fail-closed (error: userId
	// unresolved) instead of matching the stale id of a different session.
	userID := c.userID
	if !strings.EqualFold(pseudo, c.pseudo) {
		userID = ""
	}
	return Identity{Pseudo: pseudo, UserID: userID, Authenticated: true}, nil
}

// Whoami returns the account currently behind the session. The md_user cookie
// only says who logged in, so it first loads a page that HFR serves to a valid
// session only.
func (c *Client) Whoami() (Identity, error) {
	if err := c.ensureAuth(); err != nil {
		return Identity{}, err
	}
	if _, err := c.doGet(c.baseURL + profilePath); err != nil {
		return Identity{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.currentIdentity()
}

// ensureAuth checks that the client is authenticated
func (c *Client) ensureAuth() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.authed {
		return ErrNotAuthenticated
	}
	return nil
}

// baseFormData returns the common form fields for posting.
func (c *Client) baseFormData(cat string, content string) url.Values {
	c.mu.Lock()
	defer c.mu.Unlock()
	return url.Values{
		"hash_check":   {c.hashCheck},
		"cat":          {cat},
		"content_form": {content},
		"pseudo":       {c.pseudo},
		"password":     {""},
		"verifrequet":  {"1100"},
		"MsgIcon":      {"1"},
		"signature":    {"1"},
		"wysiwyg":      {"0"},
		"new":          {"0"},
		"page":         {"1"},
		"p":            {"1"},
		"sondage":      {"0"},
		"sond":         {"0"},
		"owntopic":     {"0"},
		"config":       {"hfr.inc"},
		"submit":       {"Valider+votre+message"},
	}
}

// post sends a form through client, returning the page and the cookies it set.
func (c *Client) post(client *http.Client, endpoint string, data url.Values) (*goquery.Document, []*http.Cookie, error) {
	req, err := http.NewRequest("POST", c.baseURL+endpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, nil, fmt.Errorf("post request failed: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.send(client, req)
}

// doPost sends a POST request and returns the parsed document
func (c *Client) doPost(endpoint string, data url.Values) (*goquery.Document, error) {
	doc, _, err := c.post(c.http, endpoint, data)
	return doc, err
}

// get sends a single GET request and returns the parsed document.
func (c *Client) get(fullURL string) (*goquery.Document, error) {
	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("get request failed: %w", err)
	}
	doc, _, err := c.send(c.http, req)
	return doc, err
}

// doGet is get, renewing the session once if HFR no longer accepts it. The
// caller must not hold c.mu.
func (c *Client) doGet(fullURL string) (*goquery.Document, error) {
	c.mu.Lock()
	seen := c.session
	c.mu.Unlock()

	doc, err := c.get(fullURL)
	if !errors.Is(err, ErrSessionExpired) {
		return doc, err
	}
	if err := c.renewSession(seen); err != nil {
		return nil, fmt.Errorf("session renewal failed: %w", err)
	}
	return c.get(fullURL)
}

// send runs a request and parses the page, rejecting answers that hold none.
func (c *Client) send(client *http.Client, req *http.Request) (*goquery.Document, []*http.Cookie, error) {
	req.Header.Set("User-Agent", c.ua)
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("%s request failed: %w", strings.ToLower(req.Method), err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if err := checkStatus(resp); err != nil {
		return nil, nil, err
	}
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("response parse failed: %w", err)
	}
	// HFR answers 200 to a dead session, with this notice instead of the page.
	if strings.Contains(doc.Find("div.hop").Text(), "Identifiants invalides") {
		return nil, nil, ErrSessionExpired
	}
	return doc, resp.Cookies(), nil
}

// checkStatus rejects responses that carry no forum page to parse.
func checkStatus(resp *http.Response) error {
	if resp.Header.Get("cf-mitigated") == "challenge" {
		return ErrCloudflareChallenge
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return &HfrError{Code: "http", Message: "HFR answered " + resp.Status}
	}
	return nil
}

// authenticatedPost resolves the current identity, enforces the guard, and
// only then POSTs. Returns the identity used. The identity check and the POST
// are atomic; any pre-fetch GET (e.g. Edit's edit-page load) is intentionally
// outside this lock — the guard still re-checks immediately before the POST.
//
// Concurrency assumption: the cookie jar is shared, and reads/pre-fetch GETs run
// outside c.mu. The check+POST is only truly atomic against the jar if no other
// goroutine mutates the session cookies in between. In practice this holds: every
// login, renewals included, runs under c.mu and for the same account, and HFR does
// not re-issue md_user on read GETs — concurrent GETs cannot change who the POST
// authenticates as.
// Closing this structurally (pinning the verified cookies onto the POST, or
// serializing jar access) is tracked as follow-up hardening of the #32 guard.
func (c *Client) authenticatedPost(endpoint string, data url.Values, expect, errCode string) (Identity, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id, err := c.currentIdentity()
	if err != nil {
		return Identity{}, err
	}
	if err := c.checkIdentity(id, expect); err != nil {
		return Identity{}, err
	}
	doc, err := c.doPost(endpoint, data)
	if errors.Is(err, ErrSessionExpired) {
		// HFR refused the session, so nothing was written: renew it, check the
		// account again, and send once more with the new token.
		if err := c.loginAgain(); err != nil {
			return Identity{}, fmt.Errorf("session renewal failed: %w", err)
		}
		if id, err = c.currentIdentity(); err != nil {
			return Identity{}, err
		}
		if err := c.checkIdentity(id, expect); err != nil {
			return Identity{}, err
		}
		data.Set("hash_check", c.hashCheck)
		doc, err = c.doPost(endpoint, data)
	}
	if err != nil {
		return Identity{}, unconfirmed(err)
	}
	if err := checkPostSuccess(doc, errCode); err != nil {
		return Identity{}, err
	}
	return id, nil
}

// unconfirmed marks the error of a POST that HFR may have carried out all the
// same, so that the caller does not blindly send it twice.
func unconfirmed(err error) error {
	if errors.Is(err, ErrSessionExpired) || errors.Is(err, ErrCloudflareChallenge) {
		return err // turned down before reaching the forum
	}
	return fmt.Errorf("result unknown, check on HFR before trying again: %w", err)
}

// checkPostSuccess validates that a POST was successful by checking for errors then the success marker
func checkPostSuccess(doc *goquery.Document, errCode string) error {
	answer := notice(doc)
	if err := checkResponseErrors(answer); err != nil {
		return err
	}
	// "posté avec succès" (MP, topic), "postée avec succès" (reply) or "édité avec succès" (edit)
	if strings.Contains(answer, "avec succès") {
		return nil
	}
	if answer != "" {
		return &HfrError{Code: errCode, Message: "HFR answered: " + answer}
	}
	preview := strings.TrimSpace(doc.Text())
	// The one refusal without a notice: this sentence is the whole answer.
	if strings.HasPrefix(preview, "Une erreur est survenue lors de l'envoi des données") {
		return ErrHashRejected
	}
	// Truncate body for error context
	if len(preview) > 500 {
		preview = preview[:500] + "..."
	}
	return unconfirmed(&HfrError{Code: errCode, Message: "no confirmation in the answer: " + preview})
}

// checkResponseErrors recognizes the common HFR error notices
func checkResponseErrors(answer string) error {
	errors := map[string]*HfrError{
		"Vous n'avez pas les droits pour":                    ErrNoRights,
		"Afin de prevenir les tentatives de flood":           ErrFloodLimit,
		"Afin de prévenir les tentatives de flood":           ErrFloodLimit,
		"Ce sujet est fermé":                                 ErrTopicLocked,
		"ce sujet a été fermé":                               ErrTopicLocked,
		"Vous devez être identifié":                          ErrSessionExpired,
		"Vous devez remplir tous les champs avant de poster": {Code: "post", Message: "content or subject missing"},
		"Vous devez entrez un destinataire":                  {Code: "post", Message: "recipient missing"},
	}

	for msg, hfrErr := range errors {
		if strings.Contains(answer, msg) {
			return hfrErr
		}
	}

	return nil
}

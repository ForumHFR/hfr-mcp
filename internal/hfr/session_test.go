package hfr

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

const invalidSessionPage = `<html><body><div class="hop">Identifiants invalides !</div></body></html>`

// sessionServer accepts only the newest session it issued.
type sessionServer struct {
	*httptest.Server
	mu     sync.Mutex
	logins int
	valid  bool
	refuse bool   // logins succeed but their sessions are never accepted
	deny   string // when set, page answered to every login, without any cookie
	posted []string
}

func (s *sessionServer) expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.valid = false
}

func newSessionServer(t *testing.T) *sessionServer {
	t.Helper()
	s := &sessionServer{}
	guarded := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s.mu.Lock()
			defer s.mu.Unlock()
			ck, err := r.Cookie("md_passs")
			if err != nil || !s.valid || ck.Value != fmt.Sprint(s.logins) {
				_, _ = w.Write([]byte(invalidSessionPage))
				return
			}
			h(w, r)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/login_validation.php", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		// Like HFR: a login that carries a dead session is itself rejected.
		if ck, err := r.Cookie("md_passs"); err == nil && (!s.valid || ck.Value != fmt.Sprint(s.logins)) {
			_, _ = w.Write([]byte(invalidSessionPage))
			return
		}
		s.logins++
		if s.deny != "" {
			_, _ = w.Write([]byte(s.deny))
			return
		}
		s.valid = !s.refuse
		http.SetCookie(w, &http.Cookie{Name: "md_user", Value: r.FormValue("pseudo"), Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "md_id", Value: "1214571", Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "md_passs", Value: fmt.Sprint(s.logins), Path: "/"})
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/user/editprofil.php", guarded(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `<input type="hidden" name="hash_check" value="H%d">`, s.logins)
	}))
	mux.HandleFunc("/forum2.php", guarded(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(postHTML(1)))
	}))
	mux.HandleFunc("/message.php", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html></html>"))
	})
	mux.HandleFunc("/bddpost.php", guarded(func(w http.ResponseWriter, r *http.Request) {
		s.posted = append(s.posted, r.FormValue("hash_check"))
		_, _ = w.Write([]byte(`<div class="hop">Votre message a été posté avec succès !</div>`))
	}))
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func loggedInClient(t *testing.T, s *sessionServer) *Client {
	t.Helper()
	c := newTestClient(s.URL)
	c.SetExpectedLogin("xatelitte")
	if err := c.Login("xatelitte", "pw"); err != nil {
		t.Fatalf("login: %v", err)
	}
	return c
}

func TestReadRenewsExpiredSession(t *testing.T) {
	s := newSessionServer(t)
	c := loggedInClient(t, s)
	s.expire()
	topic, err := c.ReadTopic(32, 19, 1)
	if err != nil || len(topic.Posts) != 1 {
		t.Fatalf("topic = %+v, err = %v", topic, err)
	}
	if s.logins != 2 {
		t.Fatalf("logins = %d, want 2", s.logins)
	}
}

func TestConcurrentReadsRenewSessionOnce(t *testing.T) {
	s := newSessionServer(t)
	c := loggedInClient(t, s)
	s.expire()
	if _, err := c.ReadTopicRange(32, 19, 1, 8); err != nil {
		t.Fatal(err)
	}
	if s.logins != 2 {
		t.Fatalf("logins = %d, want 2", s.logins)
	}
}

func TestReadGivesUpWhenSessionCannotBeRenewed(t *testing.T) {
	s := newSessionServer(t)
	c := loggedInClient(t, s)
	s.expire()
	s.refuse = true
	if _, err := c.ReadTopic(32, 19, 1); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("err = %v, want ErrSessionExpired", err)
	}
	if s.logins != 2 {
		t.Fatalf("logins = %d, want a single new attempt", s.logins)
	}
}

func TestReplyRenewsExpiredSessionAndPostsOnce(t *testing.T) {
	s := newSessionServer(t)
	c := loggedInClient(t, s)
	s.expire()
	if _, err := c.Reply(32, 19, "hi", "", NotifyKeep); err != nil {
		t.Fatal(err)
	}
	if len(s.posted) != 1 || s.posted[0] != "H2" {
		t.Fatalf("posts = %v, want one with the new token H2", s.posted)
	}
}

func TestReplyChecksAccountBeforeRenewing(t *testing.T) {
	s := newSessionServer(t)
	c := loggedInClient(t, s)
	s.expire()
	if _, err := c.Reply(32, 19, "hi", "someoneelse", NotifyKeep); err == nil {
		t.Fatal("expected identity refusal")
	}
	if len(s.posted) != 0 || s.logins != 1 {
		t.Fatalf("posts = %v, logins = %d", s.posted, s.logins)
	}
}

func TestWhoamiAsksHFR(t *testing.T) {
	s := newSessionServer(t)
	c := loggedInClient(t, s)
	s.expire()
	s.refuse = true
	if id, err := c.Whoami(); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("identity = %+v, err = %v, want ErrSessionExpired", id, err)
	}
}

// Whatever page HFR refuses a login with, the password is not sent again.
func TestRefusedLoginIsNotRepeated(t *testing.T) {
	for name, page := range map[string]string{"notice": invalidSessionPage, "unknown page": "<html>nope</html>"} {
		t.Run(name, func(t *testing.T) {
			s := newSessionServer(t)
			c := loggedInClient(t, s)
			s.expire()
			s.deny = page
			for range 3 {
				if _, err := c.ReadTopic(32, 19, 1); !IsLoginRefusal(err) {
					t.Fatalf("read: err = %v, want a login refusal", err)
				}
				if _, err := c.Reply(32, 19, "hi", "", NotifyKeep); !IsLoginRefusal(err) {
					t.Fatalf("reply: err = %v, want a login refusal", err)
				}
			}
			if s.logins != 2 || len(s.posted) != 0 {
				t.Fatalf("logins = %d, want one refused renewal; posts = %v", s.logins, s.posted)
			}
		})
	}
}

package hfr

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const (
	noticePage = `<html><body><div class="hop">Ce message ne vous est pas destiné, désolé <a href="/">Retour à la page précédente</a></div></body></html>`

	mpUnreadRow = `<tr class="sujet ligne_booleen"><td class="sujetCase1"><img src="https://example.test/1/closedbp.gif" title="Nouveau message. Message privé pour Alice" alt="On" /></td>
<td class="sujetCase2"></td><td scope="row" class="sujetCase3"><a href="/forum2.php?cat=prive&amp;post=101" class="cCatTopic" title="Sujet n°101">Bonjour</a></td><td class="sujetCase4">&nbsp;</td><td class="sujetCase5">&nbsp;</td><td class="sujetCase6"><a class="Tableau">Alice</a></td>
<td class="sujetCase7">5</td><td class="sujetCase8">115</td><td class="sujetCase9"><a class="Tableau">31-12-2026&nbsp;à&nbsp;21:49<br /><b>Alice</b></a></td></tr>`

	// Read by this account, but not by Carol: that is what [non lu] says.
	mpGroupRow = `<tr class="sujet ligne_booleen"><td class="sujetCase1"><img src="https://example.test/1/closedp.gif" title="Pas de nouveau message. Message privé pour Bob, Carol" alt="Off" /></td>
<td class="sujetCase2"></td><td scope="row" class="sujetCase3"><span class="red" title="Ce message n'a pas été lu par : Carol, Dave">[non lu]</span> <a href="/forum2.php?cat=prive&amp;post=102" class="cCatTopic" title="Sujet n°102">Groupe</a></td><td class="sujetCase4"><a class="cCatTopic">4</a></td><td class="sujetCase5">&nbsp;</td><td class="sujetCase6"><span title="Bob, Carol,Dave">Interlocuteurs multiples</span></td>
<td class="sujetCase7">142</td><td class="sujetCase8">861</td><td class="sujetCase9"><a class="Tableau">20-12-2026&nbsp;à&nbsp;19:11<br /><b>Bob</b></a></td></tr>`
)

func mpListPage(numbers, rows string) string {
	return `<table><tr class="cBackHeader fondForum1PagesHaut"><td class="padding" colspan="11"><div class="left"><b>&nbsp;Page&nbsp;: </b>&nbsp;` +
		numbers + `</div></td></tr>` + rows + `</table>`
}

// mpServer answers every path from pages and records the requests. Only
// bddpost.php needs no page.
type mpServer struct {
	*httptest.Server
	queries []url.Values
	posted  []url.Values
	answer  http.HandlerFunc // to a reply; nil = success
}

func newMPServer(t *testing.T, pages map[string]func(url.Values) string) (*mpServer, *Client) {
	t.Helper()
	s := &mpServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/login_validation.php", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "md_user", Value: r.FormValue("pseudo"), Path: "/"})
	})
	mux.HandleFunc("/user/editprofil.php", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<input type="hidden" name="hash_check" value="TOKEN">`))
	})
	mux.HandleFunc("/bddpost.php", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		s.posted = append(s.posted, r.PostForm)
		if s.answer != nil {
			s.answer(w, r)
			return
		}
		_, _ = w.Write([]byte(`<div class="hop">Votre réponse a été postée avec succès !</div>`))
	})
	for path, page := range pages {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			s.queries = append(s.queries, r.URL.Query())
			_, _ = w.Write([]byte(page(r.URL.Query())))
		})
	}
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	c := newTestClient(s.URL)
	c.SetExpectedLogin("xatelitte")
	if err := c.Login("xatelitte", "pw"); err != nil {
		t.Fatalf("login: %v", err)
	}
	return s, c
}

func fixed(page string) func(url.Values) string {
	return func(url.Values) string { return page }
}

func TestListMPs(t *testing.T) {
	s, c := newMPServer(t, map[string]func(url.Values) string{
		"/forum1.php": fixed(mpListPage(`<b>1</b>&nbsp;<a class="cHeader">2</a>&nbsp;<a class="cHeader">3</a>`, mpUnreadRow+mpGroupRow)),
	})
	list, err := c.ListMPs(1)
	if err != nil {
		t.Fatal(err)
	}
	want := &MPList{Page: 1, TotalPages: 3, Items: []MPItem{
		{PostID: 101, Subject: "Bonjour", With: "Alice", Unread: true, Replies: 5, LastPage: 1, LastDate: "31-12-2026 à 21:49", LastAuthor: "Alice"},
		{PostID: 102, Subject: "Groupe", With: "Bob, Carol,Dave", Group: true, UnreadBy: "Carol, Dave", Replies: 142, LastPage: 4, LastDate: "20-12-2026 à 19:11", LastAuthor: "Bob"},
	}}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("list = %+v\nwant   %+v", list, want)
	}
	if q := s.queries[0]; q.Get("cat") != "prive" || q.Get("page") != "1" {
		t.Errorf("query = %v", q)
	}
}

// From page 2 on, HFR hides the page links in spans.
func TestListMPsCountsHiddenPageLinks(t *testing.T) {
	_, c := newMPServer(t, map[string]func(url.Values) string{
		"/forum1.php": fixed(mpListPage(`<span class="md_cryptlink1F4E">1</span>&nbsp;<b>2</b>&nbsp;<span class="md_cryptlink1F4F">3</span>`, mpUnreadRow)),
	})
	list, err := c.ListMPs(2)
	if err != nil || list.TotalPages != 3 {
		t.Fatalf("list = %+v, err = %v, want 3 pages", list, err)
	}
}

func TestListMPsTellsAnEmptyPageFromARefusal(t *testing.T) {
	_, c := newMPServer(t, map[string]func(url.Values) string{"/forum1.php": fixed(mpListPage("<b>1</b>", ""))})
	if list, err := c.ListMPs(1); err != nil || len(list.Items) != 0 {
		t.Fatalf("empty inbox: list = %+v, err = %v", list, err)
	}
	_, c = newMPServer(t, map[string]func(url.Values) string{"/forum1.php": fixed(noticePage)})
	if _, err := c.ListMPs(1); err == nil || !strings.Contains(err.Error(), "ne vous est pas destiné") {
		t.Fatalf("err = %v, want HFR's notice", err)
	}
}

func TestReadMPOpensLastPage(t *testing.T) {
	s, c := newMPServer(t, map[string]func(url.Values) string{
		"/forum2.php": func(q url.Values) string {
			title := `<table><tr class="cBackHeader fondForum2Title"><th>&nbsp;Sujet : <h3>L'été &amp; co</h3></th></tr></table>`
			return paginationRow("<a>1</a><a>2</a>") + title + map[string]string{"1": postHTML(1), "2": postHTML(2)}[q.Get("page")]
		},
	})
	topic, err := c.ReadMP(101, 0)
	if err != nil {
		t.Fatal(err)
	}
	if numbers(topic) != "2" || topic.Page != 2 || topic.TotalPages != 2 || topic.Title != "L'été & co" {
		t.Errorf("topic = %+v", topic)
	}
	for _, q := range s.queries {
		if q.Get("cat") != "prive" || q.Get("post") != "101" {
			t.Errorf("query = %v", q)
		}
	}
}

func TestReadMPReportsRefusal(t *testing.T) {
	_, c := newMPServer(t, map[string]func(url.Values) string{"/forum2.php": fixed(noticePage)})
	if _, err := c.ReadMP(101, 1); err == nil || !strings.Contains(err.Error(), "ne vous est pas destiné") {
		t.Fatalf("err = %v, want HFR's notice", err)
	}
}

func TestMPNeedsLogin(t *testing.T) {
	c := newTestClient("http://unused.invalid")
	if _, err := c.ListMPs(1); err != ErrNotAuthenticated {
		t.Errorf("list: err = %v", err)
	}
	if _, err := c.ReadMP(101, 1); err != ErrNotAuthenticated {
		t.Errorf("read: err = %v", err)
	}
	if _, err := c.ReplyMP(101, "hi", ""); err != ErrNotAuthenticated {
		t.Errorf("reply: err = %v", err)
	}
}

// mpForm is the reply form HFR serves to the owner of a group.
func mpForm(cat, post string) string {
	return fmt.Sprintf(`<form name="hop" action="/bddpost.php?config=hfr.inc" method="post">
<input type="hidden" name="hash_check" value="PAGE" /><input type="hidden" name="subcat" value="0" />
<input type="hidden" name="parents" value="" /><input type="hidden" name="post" value="%s" />
<input type="hidden" name="stickold" value="" /><input type="hidden" name="new" value="0" />
<input type="hidden" name="cat" id="catid" value="%s" /><input type="hidden" name="numreponse" value="" />
<input type="hidden" name="numrep" value="" /><input type="hidden" name="page" value="1" />
<input type="hidden" name="verifrequet" value="1100" /><input type="hidden" name="sujet" value="L'été &amp; co" />
<input name="pseudo" value="xatelitte" /><input type="password" name="password" value="" />
<input name="newdest" value="Bob, Zoé Test, plus+" />
<input type="radio" value="1" name="MsgIcon" checked="checked" /><input type="radio" value="2" name="MsgIcon" />
<textarea name="content_form" id="content_form"></textarea>
<input type="submit" value="Valider votre message" name="submit" /><input type="button" value="Aperçu" />
<input type="checkbox" value="1" name="signature" checked="checked" />
<input type="checkbox" value="1" name="emaill" /></form>`, post, cat)
}

func TestReplyMPSendsTheFormBack(t *testing.T) {
	s, c := newMPServer(t, map[string]func(url.Values) string{"/message.php": fixed(mpForm("prive", "101"))})
	id, err := c.ReplyMP(101, "Salut [b]été[/b]", "")
	if err != nil || id.Pseudo != "xatelitte" {
		t.Fatalf("identity = %+v, err = %v", id, err)
	}
	want := url.Values{
		"content_form": {"Salut [b]été[/b]"},
		"hash_check":   {"PAGE"},
		"submit":       {"Valider votre message"},
		// everything else as HFR filled it in
		"subcat": {"0"}, "post": {"101"}, "cat": {"prive"}, "numrep": {""}, "page": {"1"},
		"parents": {""}, "stickold": {""}, "new": {"0"}, "numreponse": {""},
		"verifrequet": {"1100"}, "sujet": {"L'été & co"}, "pseudo": {"xatelitte"},
		"newdest": {"Bob, Zoé Test, plus+"}, "MsgIcon": {"1"}, "signature": {"1"},
	}
	if len(s.posted) != 1 || !reflect.DeepEqual(s.posted[0], want) {
		t.Errorf("posted = %v\nwant one   %v", s.posted, want)
	}
}

func TestReplyMPSendsNothing(t *testing.T) {
	without := func(field string) string {
		return strings.Replace(mpForm("prive", "101"), `name="`+field+`"`, `name="other"`, 1)
	}
	filled := func(field string) string {
		return strings.Replace(mpForm("prive", "101"), `name="`+field+`" value=""`, `name="`+field+`" value="7"`, 1)
	}
	tests := map[string]struct{ page, expect, want string }{
		"without a form":            {noticePage, "", "ne vous est pas destiné"},
		"to another conversation":   {mpForm("prive", "999"), "", "form"},
		"to a topic":                {mpForm("13", "101"), "", "form"},
		"without a token":           {without("hash_check"), "", "form"},
		"without the subject":       {without("sujet"), "", "form"},
		"without a message field":   {without("content_form"), "", "form"},
		"with another form's field": {without("content_form") + `<form><textarea name="content_form"></textarea></form>`, "", "form"},
		"on a form that edits":      {filled("numreponse"), "", "form"},
		"on a form that quotes":     {filled("numrep"), "", "form"},
		"as an unexpected account":  {mpForm("prive", "101"), "someoneelse", "someoneelse"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s, c := newMPServer(t, map[string]func(url.Values) string{"/message.php": fixed(tc.page)})
			_, err := c.ReplyMP(101, "hi", tc.expect)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
			if len(s.posted) != 0 {
				t.Errorf("posted = %v", s.posted)
			}
		})
	}
}

func TestMPListString(t *testing.T) {
	list := &MPList{Page: 1, TotalPages: 2, Items: []MPItem{
		{PostID: 101, Subject: "Bonjour", With: "Alice", Unread: true, Replies: 5, LastPage: 1, LastDate: "31-12-2026 à 21:49", LastAuthor: "Alice"},
		{PostID: 102, Subject: "Groupe", With: "Bob, Carol", Group: true, UnreadBy: "Carol", Replies: 142, LastPage: 4, LastDate: "20-12-2026 à 19:11", LastAuthor: "Bob"},
	}}
	want := `MPs page=1/2 (2 conversations)

--- post=101 | Bonjour [unread] ---
  with Alice | 5 replies | 1 pages
  last: 31-12-2026 à 21:49 by Alice

--- post=102 | Groupe [group] ---
  with Bob, Carol | 142 replies | 4 pages
  last: 20-12-2026 à 19:11 by Bob
  not read yet by: Carol

`
	if got := list.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatMP(t *testing.T) {
	got := FormatMP(&Topic{Post: 101, Page: 2, TotalPages: 2, Title: "Bonjour", Posts: []Post{
		{Numreponse: 7, Author: "Alice", Date: "31-12-2026 à 21:49:00", Content: "Salut"},
	}})
	want := "MP post=101 page=2/2 (1 posts) | Bonjour\n\n--- #7 | Alice | 31-12-2026 à 21:49:00 ---\nSalut\n\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestReplyMPOutcome(t *testing.T) {
	const success = `<div class="hop">Votre réponse a été postée avec succès !</div>`
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
	}
	tests := map[string]struct {
		answer http.HandlerFunc
		is     error  // expected error, or
		says   string // part of its text; neither = success
	}{
		"confirmed":                    {answer: page(success)},
		"confirmed beside other text":  {answer: page("<p>Ce sujet est fermé</p>" + success)},
		"confirmation outside notices": {answer: page("<p>envoyé avec succès</p>"), says: "check on HFR"},
		"flood":                        {answer: page(`<div class="hop">Afin de prevenir les tentatives de flood, vous ne pouvez</div>`), is: ErrFloodLimit},
		"closed":                       {answer: page(`<div class="hop">Désolé ce sujet a été fermé...</div>`), is: ErrTopicLocked},
		"rejected token":               {answer: page("Une erreur est survenue lors de l'envoi des données"), is: ErrHashRejected},
		"another notice":               {answer: page(`<div class="hop">Désolé, ce sujet n'existe pas <a>Retour à la page précédente</a></div>`), says: "HFR answered: Désolé, ce sujet n'existe pas"},
		"server error":                 {answer: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }, says: "check on HFR"},
		"connection lost":              {answer: func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, says: "check on HFR"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s, c := newMPServer(t, map[string]func(url.Values) string{"/message.php": fixed(mpForm("prive", "101"))})
			s.answer = tc.answer
			_, err := c.ReplyMP(101, "hi", "")
			switch {
			case tc.is != nil:
				if !errors.Is(err, tc.is) {
					t.Errorf("err = %v, want %v", err, tc.is)
				}
			case tc.says != "":
				if err == nil || !strings.Contains(err.Error(), tc.says) {
					t.Errorf("err = %v, want it to say %q", err, tc.says)
				}
			case err != nil:
				t.Errorf("err = %v, want success", err)
			}
			s.Close() // the handler may outlive a lost connection
			if len(s.posted) != 1 {
				t.Errorf("sent %d times", len(s.posted))
			}
		})
	}
}

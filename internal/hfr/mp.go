package hfr

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// SendMP sends a private message
func (c *Client) SendMP(dest, subject, content, expect string) (Identity, error) {
	data := c.baseFormData("prive", content)
	data.Set("dest", dest)
	data.Set("sujet", subject)
	data.Set("post", "")
	data.Set("numreponse", "")
	data.Set("numrep", "")
	data.Set("subcat", "")
	data.Set("parents", "")
	data.Set("stickold", "")
	data.Set("cache", "")
	data.Set("search_smilies", "")
	data.Set("ColorUsedMem", "")
	return c.authenticatedPost("/bddpost.php?config=hfr.inc", data, expect, "mp")
}

// ListMPs fetches one page of the inbox. It leaves the unread state alone.
func (c *Client) ListMPs(page int) (*MPList, error) {
	if err := c.ensureAuth(); err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	doc, err := c.listPage("prive", 0, page)
	if err != nil {
		return nil, fmt.Errorf("list MPs failed: %w", err)
	}
	pager := doc.Find("tr.fondForum1PagesHaut")
	if pager.Length() == 0 {
		return nil, &HfrError{Code: "parse", Message: "no inbox on this page" + noticeSuffix(doc)}
	}
	return &MPList{Page: page, TotalPages: maxPage(pager), Items: parseMPList(doc)}, nil
}

// ReadMP fetches one page of a private conversation. Use page=0 for the last page.
//
// Side effect: whatever the page, HFR then marks the whole conversation as read,
// and shows it to the other members of a group.
func (c *Client) ReadMP(postID, page int) (*Topic, error) {
	if err := c.ensureAuth(); err != nil {
		return nil, err
	}
	return c.readTopic("prive", postID, page)
}

// ReplyMP posts a message in an existing private conversation.
//
// It sends HFR's own reply form back with nothing but the message added: the
// form carries the subject and, for the owner of a group, its member list.
// Without that form nothing is sent. Loading it does not mark the conversation
// as read.
func (c *Client) ReplyMP(postID int, content, expect string) (Identity, error) {
	if err := c.ensureAuth(); err != nil {
		return Identity{}, err
	}
	doc, err := c.doGet(fmt.Sprintf("%s/message.php?config=hfr.inc&cat=prive&post=%d&page=1&p=1&subcat=0&sondage=0&owntopic=0&new=0",
		c.baseURL, postID))
	if err != nil {
		return Identity{}, fmt.Errorf("reply form fetch failed: %w", err)
	}
	data := preserveReplyFormFields(doc)
	if !isMPReplyForm(doc, data, postID) {
		return Identity{}, &HfrError{Code: "mp", Message: "no usable reply form for this conversation" + noticeSuffix(doc)}
	}
	data.Set("content_form", content)
	data.Set("submit", "Valider votre message")
	return c.authenticatedPost("/bddpost.php?config=hfr.inc", data, expect, "mp")
}

// isMPReplyForm reports whether data, read from doc, is a complete form for a
// plain reply in conversation postID. numrep would make it a quote, numreponse
// an edit.
func isMPReplyForm(doc *goquery.Document, data url.Values, postID int) bool {
	for _, field := range []string{"hash_check", "sujet", "pseudo", "verifrequet"} {
		if data.Get(field) == "" {
			return false
		}
	}
	return data.Get("cat") == "prive" && data.Get("post") == strconv.Itoa(postID) &&
		data.Get("numrep") == "" && data.Get("numreponse") == "" &&
		doc.Find(`form[action*="bddpost.php"] textarea[name=content_form]`).Length() > 0
}

// String lists the conversations as readable text
func (l *MPList) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "MPs page=%d/%d (%d conversations)\n\n", l.Page, l.TotalPages, len(l.Items))
	for _, mp := range l.Items {
		tags := ""
		if mp.Group {
			tags += " [group]"
		}
		if mp.Unread {
			tags += " [unread]"
		}
		fmt.Fprintf(&sb, "--- post=%d | %s%s ---\n", mp.PostID, mp.Subject, tags)
		fmt.Fprintf(&sb, "  with %s | %d replies | %d pages\n", mp.With, mp.Replies, mp.LastPage)
		fmt.Fprintf(&sb, "  last: %s by %s\n", mp.LastDate, mp.LastAuthor)
		if mp.UnreadBy != "" {
			fmt.Fprintf(&sb, "  not read yet by: %s\n", mp.UnreadBy)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// FormatMP renders a page of a private conversation as readable text
func FormatMP(mp *Topic) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "MP post=%d page=%d/%d (%d posts) | %s\n\n", mp.Post, mp.Page, mp.TotalPages, len(mp.Posts), mp.Title)
	for _, p := range mp.Posts {
		fmt.Fprintf(&sb, "--- #%d | %s | %s ---\n%s\n\n", p.Numreponse, p.Author, p.Date, p.Content)
	}
	return sb.String()
}

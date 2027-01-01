package hfr

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
)

// readSinglePage fetches and parses one topic page
func (c *Client) readSinglePage(cat string, postId, page int) (*Topic, error) {
	return c.readPage(cat, postId, page, false)
}

// readPage fetches and parses one topic page, optionally in print mode (~1000 posts/page, no signatures)
func (c *Client) readPage(cat string, postId, page int, print bool) (*Topic, error) {
	printVal := 0
	if print {
		printVal = 1
	}
	topicURL := fmt.Sprintf("%s/forum2.php?config=hfr.inc&cat=%s&post=%d&page=%d&p=1&sondage=0&owntopic=0&trash=0&trash_post=0&print=%d&numreponse=0&quote_only=0&new=0&nojs=0",
		c.baseURL, cat, postId, page, printVal)

	doc, err := c.doGet(topicURL)
	if err != nil {
		return nil, fmt.Errorf("read topic failed: %w", err)
	}

	posts := parsePosts(doc)
	if len(posts) == 0 {
		return nil, &HfrError{Code: "parse", Message: "no message found on this page" + noticeSuffix(doc)}
	}
	return &Topic{
		Cat:        cat,
		Post:       postId,
		Title:      strings.TrimSpace(doc.Find("tr.fondForum2Title h3").First().Text()),
		Page:       page,
		TotalPages: parseTotalPages(doc),
		Posts:      posts,
	}, nil
}

// ReadTopicPrint fetches a topic in print mode (~1000 posts/page, no signatures).
// page=0 is the last page. Use last=N to keep only the last N posts (0 = all);
// with page=0 they are the last N of the topic, read across pages if needed.
func (c *Client) ReadTopicPrint(catID, postId, page, last int) (*Topic, error) {
	cat := strconv.Itoa(catID)
	fromEnd := page == 0
	if fromEnd {
		page = 1 // tells how many print pages there are
	}
	topic, err := c.readPage(cat, postId, page, true)
	if err != nil {
		return nil, err
	}
	if fromEnd && topic.TotalPages > 1 {
		if topic, err = c.readPage(cat, postId, topic.TotalPages, true); err != nil {
			return nil, err
		}
	}
	for p := topic.Page - 1; fromEnd && p >= 1 && len(topic.Posts) < last; p-- {
		prev, err := c.readPage(cat, postId, p, true)
		if err != nil {
			return nil, err
		}
		// HFR repeats the last post of a page at the top of the next one.
		if prev.Posts[len(prev.Posts)-1].Numreponse == topic.Posts[0].Numreponse {
			topic.Posts = topic.Posts[1:]
		}
		topic.Posts = append(prev.Posts, topic.Posts...)
	}
	if last > 0 && len(topic.Posts) > last {
		topic.Posts = topic.Posts[len(topic.Posts)-last:]
	}
	return topic, nil
}

// ReadTopic fetches a single topic page. Use page=0 for the last page.
func (c *Client) ReadTopic(cat, postId, page int) (*Topic, error) {
	return c.readTopic(strconv.Itoa(cat), postId, page)
}

func (c *Client) readTopic(cat string, postId, page int) (*Topic, error) {
	if page == 0 {
		// Fetch page 1 to discover total pages, then fetch the last
		first, err := c.readSinglePage(cat, postId, 1)
		if err != nil {
			return nil, err
		}
		if first.TotalPages <= 1 {
			return first, nil
		}
		topic, err := c.readSinglePage(cat, postId, first.TotalPages)
		if err != nil {
			return nil, err
		}
		topic.TotalPages = first.TotalPages
		return topic, nil
	}
	return c.readSinglePage(cat, postId, page)
}

// ReadTopicRange fetches multiple pages concurrently and returns a single merged Topic.
// Use from=0 to mean "last page", negative values for relative (e.g. from=-9, to=0 = last 10 pages).
func (c *Client) ReadTopicRange(catID, postId, from, to int) (*Topic, error) {
	cat := strconv.Itoa(catID)
	// Resolve total pages if we need relative/last references
	if from <= 0 || to <= 0 {
		first, err := c.readSinglePage(cat, postId, 1)
		if err != nil {
			return nil, err
		}
		total := first.TotalPages
		if from <= 0 {
			from = total + from
		}
		if to <= 0 {
			to = total + to
		}
		if from < 1 {
			from = 1
		}
		if to < 1 {
			to = 1
		}
	}

	if from > to {
		from, to = to, from
	}

	count := to - from + 1
	results := make([]*Topic, count)
	errs := make([]error, count)

	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(idx, page int) {
			defer wg.Done()
			results[idx], errs[idx] = c.readSinglePage(cat, postId, page)
		}(i, from+i)
	}
	wg.Wait()

	// Check errors
	for i, err := range errs {
		if err != nil {
			return nil, fmt.Errorf("page %d: %w", from+i, err)
		}
	}

	// Merge all posts in order
	merged := &Topic{
		Cat:        cat,
		Post:       postId,
		Title:      results[0].Title,
		Page:       from,
		TotalPages: results[0].TotalPages,
	}
	for _, t := range results {
		merged.Posts = append(merged.Posts, t.Posts...)
	}

	return merged, nil
}

// ListTopics fetches the topic listing for a category/subcategory.
func (c *Client) ListTopics(cat, subcat, page int) (*TopicList, error) {
	if page < 1 {
		page = 1
	}
	doc, err := c.listPage(strconv.Itoa(cat), subcat, page)
	if err != nil {
		return nil, fmt.Errorf("list topics failed: %w", err)
	}

	return &TopicList{
		Cat:        cat,
		Subcat:     subcat,
		Page:       page,
		TotalPages: parseListTotalPages(doc),
		Topics:     parseTopicList(doc),
	}, nil
}

// listPage fetches one page of a category listing, or of the inbox
func (c *Client) listPage(cat string, subcat, page int) (*goquery.Document, error) {
	return c.doGet(fmt.Sprintf("%s/forum1.php?config=hfr.inc&cat=%s&subcat=%d&page=%d&sondage=0&owntopic=0&trash=0&trash_post=0&moderation=0&new=0&nojs=0&subcatgroup=0",
		c.baseURL, cat, subcat, page))
}

// FetchQuote retrieves the BBCode quote for one or more messages via HFR's message.php reply page.
// For multiple numreponses, it sets the multiquote cookie so HFR returns all quotes in a single request.
func (c *Client) FetchQuote(cat, postId int, numreponses ...int) (string, error) {
	if err := c.ensureAuth(); err != nil {
		return "", err
	}
	if len(numreponses) == 0 {
		return "", &HfrError{Code: "quote", Message: "at least one numreponse required"}
	}

	// Set multiquote cookie: quoteshardwarefr-{cat}-{post}=|num1|num2|...
	u, _ := url.Parse(c.baseURL)
	cookieVal := ""
	for _, nr := range numreponses {
		cookieVal += fmt.Sprintf("|%d", nr)
	}
	c.http.Jar.SetCookies(u, []*http.Cookie{{
		Name:  fmt.Sprintf("quoteshardwarefr-%d-%d", cat, postId),
		Value: cookieVal,
	}})

	quoteURL := fmt.Sprintf("%s/message.php?config=hfr.inc&cat=%d&post=%d&numrep=%d&page=1&p=1&new=0",
		c.baseURL, cat, postId, numreponses[0])

	doc, err := c.doGet(quoteURL)
	if err != nil {
		return "", fmt.Errorf("fetch quote failed: %w", err)
	}

	bbcode := strings.TrimSpace(doc.Find("textarea#content_form").Text())
	if bbcode == "" {
		return "", &HfrError{Code: "quote", Message: "quote textarea empty — check cat/post/numreponse params"}
	}

	return bbcode, nil
}

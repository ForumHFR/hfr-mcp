package hfr

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func postHTML(n int) string {
	return fmt.Sprintf(`<table class="messagetable"><tr><td class="messCase1"><a name="t%d"></a><b class="s2">x</b></td><td class="messCase2"><div id="para%d">msg %d</div></td></tr></table>`, n, n, n)
}

// topicServer serves the given post ids page by page, repeating the last post
// of a page at the top of the next one, as HFR does.
func topicServer(t *testing.T, pages ...[]int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		var nums, posts strings.Builder
		for i := range pages {
			fmt.Fprintf(&nums, "<a>%d</a>", i+1)
		}
		if page > 1 {
			prev := pages[page-2]
			posts.WriteString(postHTML(prev[len(prev)-1]))
		}
		for _, n := range pages[page-1] {
			posts.WriteString(postHTML(n))
		}
		_, _ = w.Write([]byte(paginationRow(nums.String()) + posts.String()))
	}))
}

func numbers(topic *Topic) string {
	var out []string
	for _, p := range topic.Posts {
		out = append(out, strconv.Itoa(p.Numreponse))
	}
	return strings.Join(out, " ")
}

func TestPrintLastReturnsNewestPosts(t *testing.T) {
	srv := topicServer(t, []int{1, 2, 3}, []int{4, 5, 6}, []int{7, 8})
	defer srv.Close()
	for last, want := range map[int]string{2: "7 8", 5: "4 5 6 7 8", 50: "1 2 3 4 5 6 7 8"} {
		topic, err := newTestClient(srv.URL).ReadTopicPrint(32, 19, 0, last)
		if err != nil {
			t.Fatalf("last=%d: %v", last, err)
		}
		if got := numbers(topic); got != want {
			t.Errorf("last=%d: posts = %s, want %s", last, got, want)
		}
	}
}

func TestReadPageWithoutPostsIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html><body>rien</body></html>"))
	}))
	defer srv.Close()
	if topic, err := newTestClient(srv.URL).ReadTopic(32, 19, 1); err == nil {
		t.Fatalf("got %d posts and no error", len(topic.Posts))
	}
}

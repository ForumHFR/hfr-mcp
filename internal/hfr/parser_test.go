package hfr

import "testing"

// paginationRow mimics the row HFR puts above the messages.
func paginationRow(numbers string) string {
	return `<table><tr class="cBackHeader fondForum2PagesHaut"><td class="padding" colspan="2"><div class="left"><b>&nbsp;Page&nbsp;: </b>&nbsp;` +
		numbers + `</div><div class="pagepresuiv"><a href="#bas" class="cHeader">Bas de page</a></div></td></tr></table>`
}

func TestParseTotalPages(t *testing.T) {
	const quoted = `<table><tr><td><a href="/hfr/ia/autre-sujet_99_207.htm">vu ailleurs</a></td></tr></table>`
	tests := map[string]struct {
		html string
		want int
	}{
		"logged in: the hidden page field is the next page": {
			paginationRow(`<b>1</b> <a href="/hfr/ia/x-sujet_19_2.htm">2</a> <a href="/hfr/ia/x-sujet_19_5.htm">5</a>`) +
				`<form><input type="hidden" name="page" value="2" /></form>`, 5},
		"links to other topics are ignored": {
			paginationRow(`<b>1</b> <a href="/hfr/ia/x-sujet_19_6.htm">6</a>`) + quoted, 6},
		"on the last page the total is the bold number": {
			paginationRow(`<a href="/hfr/ia/x-sujet_19_1.htm">1</a> .. <a href="/hfr/ia/x-sujet_19_71.htm">71</a> <b>72</b>`), 72},
		"print mode": {
			paginationRow(`<b>1</b> <a href="/forum2.php?cat=32&amp;post=19&amp;page=2&amp;print=1">2</a> <a href="/forum2.php?cat=32&amp;post=19&amp;page=3&amp;print=1">3</a>`), 3},
		"no pagination row": {quoted, 1},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := parseTotalPages(parseDoc(t, tc.html)); got != tc.want {
				t.Fatalf("total = %d, want %d", got, tc.want)
			}
		})
	}
}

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

// message wraps the HTML of a message as HFR does.
func message(content string) string {
	return `<table class="messagetable"><tr><td class="messCase1"><a name="t7"></a><b class="s2">Alice</b></td>` +
		`<td class="messCase2"><div id="para7">` + content + `</div></td></tr></table>`
}

func TestPostContent(t *testing.T) {
	const end = `<div style="clear: both;"> </div></p>`
	tests := map[string]struct{ html, want string }{
		"line breaks": {
			`<p>réponse envoyée par hfr_mp_reply.<br /><strong>été</strong>` + end,
			"réponse envoyée par hfr_mp_reply.\nété"},
		"a raw newline next to a line break does not count": {
			"<p>un\r<br />deux\n    <br />trois\nquatre" + end,
			"un\ndeux\ntrois quatre"},
		"empty lines": {
			"<p>un\r<br />&nbsp;<br />deux<br />&nbsp;<br />&nbsp;<br />trois" + end,
			"un\n\ndeux\n\ntrois"},
		"quote, then reply": {
			`<div class="container"><table class="citation"><tr class="none"><td><b class="s1"><a class="Topic">Bob a écrit :</a></b><br /><br /><p>Ça marche ?<br /></p></td></tr></table></div><p><br />Oui.` + end,
			"Bob a écrit :\n\nÇa marche ?\n\nOui."},
		"list": {
			"<p>Versions :</p><ul><li> 1.0 : <strike>sortie</strike>\n</li><li> 1.1 : sortie\n</li></ul><p>Fin" + end,
			"Versions :\n1.0 : sortie\n1.1 : sortie\nFin"},
		"code keeps its indentation and empty lines": {
			`<table class="code"><tr class="none"><td><b class="s1">Code :</b><br /><ol id="code1" class="olcode"><li><span style="color:blue">int</span> main()</li><li>{</li><li>&nbsp; &nbsp; <i>// un</i></li><li></li><li>&nbsp; &nbsp; f();</li><li>}</li></ol></td></tr></table>`,
			"Code :\nint main()\n{\n    // un\n\n    f();\n}"},
		"highlighted code": {
			`<table class="code"><tr class="none"><td><b class="s1">Code :</b><br /><pre class="perl"><ol><li class="li1"><div class="de1"><span class="kw1">while</span> &nbsp;<span>(</span>1<span>)</span> {</div></li><li class="li1"><div class="de1"> &nbsp; &nbsp;f();</div></li><li class="li1"><div class="de1">}</div></li></ol></pre></td></tr></table>`,
			"Code :\nwhile  (1) {\n    f();\n}"},
		"fixed": {
			`<table class="fixed"><tr class="none"><td><p>a &nbsp; b<br />&nbsp;&nbsp;c<br /></p></td></tr></table>&nbsp;<p>suite` + end,
			"a   b\n  c\n\nsuite"},
		"indentation of the first line": {
			`<table class="fixed"><tr class="none"><td><p>&nbsp; a<br />b</p></td></tr></table>`,
			"  a\nb"},
		"spoiler": {
			`<div class="container"><table class="spoiler"><tr class="none"><td><b class="s1Topic">Spoiler :</b><br /><br /><div class="Topic masque"><p>un<br />deux</p></div></td></tr></table></div>`,
			"Spoiler :\n\nun\ndeux"},
		"edit notice and signature are left out": {
			`<p>texte` + end + `<div class="edited"><a class="cLink">Message cité 2 fois</a><br />Message édité par Alice le 04-05-2026&nbsp;à&nbsp;14:00:58</div><br />` +
				"<span class=\"signature\"> ---------------\n\t\t\t<br />ligne 1\r<br />ligne 2<br /><div style=\"clear: both;\"> </div></span>",
			"texte"},
		"a message may talk about them": {
			"<p>---------------\r<br />Message cité 1 fois" + end,
			"---------------\nMessage cité 1 fois"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			posts := parsePosts(parseDoc(t, message(tc.html)))
			if len(posts) != 1 {
				t.Fatalf("%d posts, want 1", len(posts))
			}
			if got := posts[0].Content; got != tc.want {
				t.Errorf("content = %q\nwant      %q", got, tc.want)
			}
		})
	}
}

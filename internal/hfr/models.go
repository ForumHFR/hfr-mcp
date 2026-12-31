package hfr

// Post represents a single forum post
type Post struct {
	Numreponse int
	Author     string
	Date       string
	Content    string
}

// Topic holds metadata about a forum topic page
type Topic struct {
	Cat        string // a number, or "prive" for a private conversation
	Post       int
	Title      string
	Page       int
	TotalPages int
	Posts      []Post
}

// TopicListItem represents a topic in a category listing
type TopicListItem struct {
	PostID     int
	Title      string
	Author     string
	Replies    int
	Views      int
	LastPage   int
	LastDate   string
	LastAuthor string
	Sticky     bool
}

// TopicList holds results from a category listing page
type TopicList struct {
	Cat        int
	Subcat     int
	Page       int
	TotalPages int
	Topics     []TopicListItem
}

// MPItem represents a private conversation in the inbox
type MPItem struct {
	PostID     int
	Subject    string
	With       string // the other party, or the members of a group (HFR cuts long lists)
	Group      bool
	Unread     bool   // by this account
	UnreadBy   string // members who have not read it yet
	Replies    int
	LastPage   int
	LastDate   string
	LastAuthor string
}

// MPList holds one page of the inbox
type MPList struct {
	Page       int
	TotalPages int
	Items      []MPItem
}

// EditInfo holds info parsed from an edit page
type EditInfo struct {
	IsFirstPost bool
	Subcat      string
	Subject     string
}

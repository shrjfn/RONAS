// Package email builds the transactional messages the platform can send.
//
// A template returns a list of blocks, and Render turns the same list into the
// HTML part and the plain-text part, so the two cannot drift apart. Every
// template is in one registry (see Names). The privacy rules the templates
// follow hold by construction: no health context, no names, no message text,
// and nothing a client wrote. A template takes times and links, never free text.
package email

// Locale is the recipient's language. fa is right-to-left.
type Locale string

const (
	// FA is Persian.
	FA Locale = "fa"
	// EN is English.
	EN Locale = "en"
)

// ParseLocale maps any value other than "en" to Persian, the product default.
func ParseLocale(v string) Locale {
	if v == "en" {
		return EN
	}
	return FA
}

// Block is one piece of a message body.
type Block struct {
	Kind    string // heading, text, button, details, callout, code, divider, note
	Text    string
	Label   string
	Href    string
	Variant string // button: primary or quiet
	Tone    string // callout: info, warn, or urgent
	Caption string // code
	Rows    []Row  // details
}

// Row is one label and value in a details block.
type Row struct{ Label, Value string }

// Content is a message before rendering.
type Content struct {
	// Subject is visible in shared inboxes, so it carries no health context.
	Subject string
	// Preheader is the inbox preview text. Same rule as the subject.
	Preheader string
	Blocks    []Block
}

// Rendered is a finished message.
type Rendered struct {
	Subject string
	HTML    string
	Text    string
}

func h(text string) Block    { return Block{Kind: "heading", Text: text} }
func para(text string) Block { return Block{Kind: "text", Text: text} }
func note(text string) Block { return Block{Kind: "note", Text: text} }
func divider() Block         { return Block{Kind: "divider"} }

func btn(label, href string) Block {
	return Block{Kind: "button", Label: label, Href: href, Variant: "primary"}
}

func quiet(label, href string) Block {
	return Block{Kind: "button", Label: label, Href: href, Variant: "quiet"}
}

func details(rows ...Row) Block { return Block{Kind: "details", Rows: rows} }

func callout(text, tone string) Block { return Block{Kind: "callout", Text: text, Tone: tone} }

func code(value, caption string) Block { return Block{Kind: "code", Text: value, Caption: caption} }

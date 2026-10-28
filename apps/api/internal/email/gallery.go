package email

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Gallery is the development template gallery at GET /api/dev/emails.
//
// Every template is rendered with fixture data in both locales, so RTL
// mirroring and Persian digits can be checked without a real send. It is off in
// production: the fixture copy is not something to expose publicly.
type Gallery struct {
	// Env supplies the configured public origin. Previews are re-pointed at the
	// origin the request came from, which is by definition this server.
	Env Env
	// Production turns the route into a 404.
	Production bool
}

var galleryLocales = []Locale{EN, FA}

// Mount registers GET /api/dev/emails.
func (g Gallery) Mount(r *gin.Engine) { r.GET("/api/dev/emails", g.serve) }

func (g Gallery) serve(c *gin.Context) {
	if g.Production {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	name := c.Query("t")
	if name == "" {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(galleryIndex()))
		return
	}
	known := false
	for _, n := range Names() {
		if n == name {
			known = true
			break
		}
	}
	if !known {
		c.JSON(http.StatusNotFound, gin.H{"error": "unknown template", "known": Names()})
		return
	}
	locale := EN
	if c.Query("l") == "fa" {
		locale = FA
	}
	content, _ := Fixture(g.Env, name, locale)
	mail := Render(g.Env, content, locale)
	if c.Query("format") == "text" {
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(g.localise(mail.Subject+"\n\n"+mail.Text, c.Request)))
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(g.localise(mail.HTML, c.Request)))
}

// localise swaps the configured origin for the one this request used.
func (g Gallery) localise(body string, r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	here := scheme + "://" + r.Host
	configured := g.Env.origin()
	if configured == here || r.Host == "" {
		return body
	}
	return strings.ReplaceAll(body, configured, here)
}

func galleryIndex() string {
	var rows strings.Builder
	for _, name := range Names() {
		fmt.Fprintf(&rows, "<tr>\n        <td>%s</td>\n", name)
		for _, l := range galleryLocales {
			fmt.Fprintf(&rows, `        <td><a href="?t=%[1]s&l=%[2]s">html</a> · <a href="?t=%[1]s&l=%[2]s&format=text">text</a></td>`+"\n", name, l)
		}
		rows.WriteString("      </tr>")
	}
	var heads strings.Builder
	for _, l := range galleryLocales {
		fmt.Fprintf(&heads, "<th>%s</th>", l)
	}
	return fmt.Sprintf(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>RONAS email templates</title>
  <style>
    body{font:14px/1.6 -apple-system,Segoe UI,Roboto,sans-serif;background:#fafaf8;color:#203621;padding:40px;}
    h1{font:600 20px/1.3 Georgia,serif;margin:0 0 4px;}
    p{color:#6b816b;margin:0 0 24px;}
    table{border-collapse:collapse;background:#fff;border:1px solid #e4ede4;border-radius:8px;overflow:hidden;}
    th,td{padding:9px 16px;text-align:left;border-bottom:1px solid #f1f6f1;}
    th{font-size:11px;letter-spacing:.08em;text-transform:uppercase;color:#8b9d8b;}
    tr:last-child td{border-bottom:0;}
    a{color:#578257;}
  </style></head><body>
  <h1>Email templates</h1>
  <p>%d templates × %d locales, rendered with fixture data.</p>
  <table><tr><th>Template</th>%s</tr>%s</table>
  </body></html>`, len(Names()), len(galleryLocales), heads.String(), rows.String())
}

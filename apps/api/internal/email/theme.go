package email

// Email-safe mirror of the First Light tokens in globals.css. Values are
// literal because email clients cannot read CSS custom properties.
type palette struct {
	canvas, surface, ink, mist, faint, line string
	brand, brandDeep, brandWash, onBrand    string
	warnInk, warnWash, warnLine             string
	urgentInk, urgentWash, urgentLine       string
}

var light = palette{
	canvas: "#fafaf8", surface: "#ffffff", ink: "#203621", mist: "#6b816b", faint: "#8b9d8b", line: "#e4ede4",
	brand: "#6b9b6b", brandDeep: "#578257", brandWash: "#f3f7f3", onBrand: "#ffffff",
	warnInk: "#8a6f1e", warnWash: "#fbf7ea", warnLine: "#e8dcae",
	urgentInk: "#8c3a2e", urgentWash: "#fbf1ef", urgentLine: "#eccfc9",
}

var dark = palette{
	canvas: "#0b140c", surface: "#172618", ink: "#e8efe7", mist: "#9db09c", faint: "#7d8f7c", line: "#253a26",
	brand: "#8dbb8d", brandDeep: "#a8cfa8", brandWash: "#182a19", onBrand: "#0c160c",
	warnInk: "#e2ce82", warnWash: "#221d10", warnLine: "#3d3520",
	urgentInk: "#eab5aa", urgentWash: "#241512", urgentLine: "#43241e",
}

// band is the moss footer. It is dark in both schemes and needs no override.
var band = struct{ ground, ink, muted, faint, rule, link string }{
	ground: "#111d12", ink: "#ffffff", muted: "#9fae9f", faint: "#7e8d7e", rule: "#2a3b2c", link: "#b8d4b4",
}

// Font stacks use single quotes: they are written into style="..." attributes,
// and a double quote would close the attribute and drop every later declaration.
const (
	faStack   = `Vazirmatn, Tahoma, 'Iranian Sans', Arial, sans-serif`
	enBody    = `-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif`
	enDisplay = `Georgia, 'Times New Roman', Times, serif`
)

func fonts(l Locale) (body, display string) {
	if l == FA {
		return faStack, faStack
	}
	return enBody, enDisplay
}

// direction resolves the document direction and text alignment once. Email
// clients ignore CSS logical properties, so templates stay direction-agnostic.
func direction(l Locale) (dir, align string) {
	if l == FA {
		return "rtl", "right"
	}
	return "ltr", "left"
}

// logoSize is the display size of the wordmark PNGs the web app serves.
var logoSize = map[Locale][2]int{EN: {142, 26}, FA: {101, 40}}

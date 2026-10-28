// Package validate holds the small checks the zod schemas express in the web app.
package validate

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	// Embedded zone data so a zone resolves the same on every host, including Windows.
	_ "time/tzdata"
)

var e164 = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)

// JSLen is the length zod measures: UTF-16 code units, like String.prototype.length.
func JSLen(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// Len reports whether the JS length of s is within [min, max].
func Len(s string, min, max int) bool {
	n := JSLen(s)
	return n >= min && n <= max
}

// Trim is the same whitespace trim zod's .trim() applies.
func Trim(s string) string {
	return strings.TrimSpace(s)
}

// E164 is the only phone shape Twilio accepts: + then 8 to 15 digits, no leading zero.
func E164(s string) bool {
	return e164.MatchString(s)
}

// Timezone is true for a name of 1 to 64 characters that the IANA database
// resolves. "Local" is rejected: it names the server, not a place.
func Timezone(s string) bool {
	if !Len(s, 1, 64) || s == "Local" {
		return false
	}
	_, err := time.LoadLocation(s)
	return err == nil
}

// OneOf reports whether v is in list.
func OneOf(v string, list []string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// EachOneOf reports whether every element of values is in vocab.
func EachOneOf(values, vocab []string) bool {
	for _, v := range values {
		if !OneOf(v, vocab) {
			return false
		}
	}
	return true
}

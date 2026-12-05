// Package normalize turns attacker-controlled text into one canonical form
// before rules look at it. Attackers hide payloads with encoding tricks
// (%27, &#39;, UN/**/ION, MiXeD case); rules are written against the clean form.
package normalize

import (
	"html"
	"regexp"
	"strings"
)

const maxPasses = 5 // decoding rounds; stops decode bombs and catches %252e style double encoding

// Normalize runs the whole pipeline. Order matters: decode first, then simplify.
func Normalize(s string) string {
	s = decodeRepeatedly(s)
	s = strings.ReplaceAll(s, "\x00", "") // null bytes are used to truncate paths
	s = strings.ReplaceAll(s, `\`, "/")   // treat Windows separators like Unix ones
	s = strings.ToLower(s)
	s = stripComments(s)
	return collapseSpace(s)
}

// decodeRepeatedly applies URL-decoding then HTML-entity decoding until nothing changes.
func decodeRepeatedly(s string) string {
	for i := 0; i < maxPasses; i++ {
		next := html.UnescapeString(urlDecode(s))
		if next == s {
			break
		}
		s = next
	}
	return s
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// urlDecode is a forgiving %XX decoder. The standard library one returns an error on
// a bad escape like "100%"; a WAF must never give up, so we leave bad escapes alone.
// '+' becomes a space, as in form encoding.
func urlDecode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '+':
			b.WriteByte(' ')
		case c == '%' && i+2 < len(s) && hexVal(s[i+1]) >= 0 && hexVal(s[i+2]) >= 0:
			b.WriteByte(byte(hexVal(s[i+1])<<4 | hexVal(s[i+2])))
			i += 2
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

var blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// stripComments removes /* ... */ so "un/**/ion sel/**/ect" becomes "union select" -> "unionselect".
// Rules use \s* between keywords so both forms match.
func stripComments(s string) string { return blockComment.ReplaceAllString(s, "") }

// collapseSpace turns any run of whitespace (tabs, newlines...) into a single space.
func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

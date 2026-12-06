// Package payloads holds the shared corpus of textbook test inputs used by the tests in
// several packages (and, from weeks 9-10, by the attack lab). It is a normal package,
// not a _test.go file, because names declared in _test.go files are only visible to the
// tests of their own package.
//
// Only standard, well-known test strings belong here.
package payloads

import "net/url"

// LoginBypasses are textbook authentication-bypass strings typed into a username field.
// Each one, and its URL-encoded and double-encoded forms, must be blocked.
var LoginBypasses = []string{
	"admin' --", "admin'--", "admin' #", "admin'/*",
	"' or ''='", "' or 1=1--", "') or ('1'='1", "admin' or '1'='1",
}

// ProseWithQuotesAndDashes looks a little like SQL (quotes, "--", select/from) but is
// normal text. None of it may be blocked.
var ProseWithQuotesAndDashes = []string{
	"O'Brien -- manager", "the '90s -- great years", "it's here -- see below", "Rock 'n' roll",
	"select a seat from the map", "In SQL you write SELECT name FROM users WHERE id = 1, right?",
}

// Variants returns s as typed, URL-encoded once, and URL-encoded twice
// (double encoding is a common trick to slip past filters that decode only once).
func Variants(s string) []string {
	once := url.QueryEscape(s)
	return []string{s, once, url.QueryEscape(once)}
}

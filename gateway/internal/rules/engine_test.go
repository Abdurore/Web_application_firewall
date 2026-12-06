package rules

import (
	"testing"

	"github.com/abdurore/web_application_firewall/gateway/internal/payloads"
)

const rulesPath = "../../rules.yaml"

func load(t *testing.T) *RuleSet {
	t.Helper()
	rs, err := LoadFile(rulesPath)
	if err != nil {
		t.Fatalf("load rules: %v", err)
	}
	return rs
}

// attacks: for EVERY rule id, strings that rule must match (raw, un-normalised input,
// including encoded variants). TestEveryRuleHasAttackCases fails if a rule has no entry.
var attacks = map[string][]string{
	"sqli-001": {"' OR '1'='1", "admin' or 1=1--", "x\" AND \"a\"=\"a", "%27%20OR%20%271%27%3D%271", "' or ''='", "') or ('1'='1", "')) OR (('a'='a"},
	"sqli-002": {"1 OR 1=1", "5 and 2=2", "1%20OR%201%3D1"},
	"sqli-003": {"1 UNION SELECT null,null", "1 UNION ALL SELECT username,password FROM users", "1 un/**/ion sel/**/ect 1", "1%20UnIoN%20SeLeCt%201"},
	"sqli-004": {"1; DROP TABLE users", "1;DELETE FROM users", "x; insert into t values(1)", "1; UPDATE users SET admin=1"},
	"sqli-005": {"admin'--", "admin' -- ", "x'%20--", "admin' #", "admin'#", "admin'/*", "admin' /* rest", "admin'/**/--"},
	"sqli-006": {"1' AND SLEEP(5)--", "1 AND benchmark(1000000,md5(1))", "1; WAITFOR DELAY '0:0:5'", "pg_sleep(10)"},
	"sqli-007": {"SELECT * FROM users", "select username, password from accounts"},
	"sqli-008": {"select table_name from information_schema.tables", "sqlite_master", "pg_catalog.pg_user"},

	"xss-001": {"<script>alert(1)</script>", "<SCRIPT SRC=//evil/x.js>", "%3Cscript%3Ealert(1)%3C/script%3E", "&lt;script&gt;alert(1)"},
	"xss-002": {"<img src=x onerror=alert(1)>", "<body onload=alert(1)>", "<svg/onload=alert(1)>", "<a href=\"#\" onclick = \"x()\">"},
	"xss-003": {"javascript:alert(1)", "JaVaScRiPt : alert(document.cookie)", "&#106;avascript:alert(1)"},
	"xss-004": {"<iframe src=//evil>", "<svg><circle/></svg>", "<object data=x>", "< embed src=x>"},
	"xss-005": {"document.cookie", "eval(atob('x'))", "alert(1)", "document.write(x)"},

	"pt-001": {"../../etc/passwd", "..%2f..%2fsecret", "%252e%252e%252fsecret", "..\\..\\windows", "....//....//x/../y/../"},
	"pt-002": {"/etc/passwd", "file=/etc/shadow", "/proc/self/environ"},
	"pt-003": {"c:\\windows\\win.ini", "..\\boot.ini", "win.ini"},
	"pt-004": {"/.env", "/.git/config", "/app/.ssh/id_rsa", "id_rsa"},
}

// clean: everyday inputs that must stay under the default threshold (5).
var clean = []string{
	"O'Brien", "o'brien's pub", "select a seat", "please select a seat from the list",
	"union station", "Rock & Roll", "I <3 Go", "drop-down menu", "script writing tips",
	"1=1 math", "what's up?", "javascript tutorial", "hello world", "my.file.txt",
	"search/results/page", "Tom & Jerry", "it's 5 o'clock", "update your profile",
	"delete my account", "cats or dogs", "AND or OR gates", "the union of two sets",
	"price < 100 and > 50", "100% organic", "email me at a@b.com",
}

const threshold = 5

func TestEveryRuleHasAttackCases(t *testing.T) {
	for _, r := range load(t).Rules {
		if len(attacks[r.ID]) < 2 {
			t.Errorf("rule %s has fewer than 2 attack test cases", r.ID)
		}
	}
	for id := range attacks {
		found := false
		for _, r := range load(t).Rules {
			found = found || r.ID == id
		}
		if !found {
			t.Errorf("attack cases for unknown rule %s", id)
		}
	}
}

func TestEachRuleMatchesItsAttacks(t *testing.T) {
	rs := load(t)
	for id, cases := range attacks {
		for _, in := range cases {
			v := rs.Evaluate([]Input{{Location: "query", Value: in}})
			found := false
			for _, m := range v.Matches {
				found = found || m == id
			}
			if !found {
				t.Errorf("rule %s did not match %q (matched: %v)", id, in, v.Matches)
			}
		}
	}
}

func TestCleanInputsAreNotBlocked(t *testing.T) {
	rs := load(t)
	for _, in := range clean {
		for _, loc := range []string{"path", "query", "body", "header"} {
			if v := rs.Evaluate([]Input{{Location: loc, Value: in}}); v.Score >= threshold {
				t.Errorf("clean input %q scored %d (%v) in %s", in, v.Score, v.Matches, loc)
			}
		}
	}
}

// Full attack strings should be blocked (score >= threshold) on their own.
func TestRealAttacksReachThreshold(t *testing.T) {
	rs := load(t)
	for _, in := range []string{
		"' OR 1=1--", "admin' or '1'='1", "1 UNION SELECT 1,2", "<script>alert(1)</script>",
		"<img src=x onerror=alert(1)>", "../../secret/flag.txt", "..%252f..%252fsecret%252fflag.txt",
		"/etc/passwd", "1; DROP TABLE users", "javascript:alert(1)",
	} {
		if v := rs.Evaluate([]Input{{Location: "query", Value: in}}); v.Score < threshold {
			t.Errorf("attack %q only scored %d (%v)", in, v.Score, v.Matches)
		}
	}
}

func TestRuleCountsOncePerRequest(t *testing.T) {
	rs := load(t)
	one := rs.Evaluate([]Input{{Location: "query", Value: "<script>"}})
	two := rs.Evaluate([]Input{{Location: "query", Value: "<script>"}, {Location: "body", Value: "<script>"}})
	if one.Score != two.Score {
		t.Errorf("score changed with repeated input: %d vs %d", one.Score, two.Score)
	}
}

func TestTargetsAndDisabled(t *testing.T) {
	rs, err := Parse([]byte(`rules:
  - {id: a, name: a, category: x, pattern: 'evil', score: 5, enabled: true, targets: [path]}
  - {id: b, name: b, category: x, pattern: 'bad', score: 5, enabled: false}
`))
	if err != nil {
		t.Fatal(err)
	}
	if v := rs.Evaluate([]Input{{Location: "query", Value: "evil"}}); v.Score != 0 {
		t.Error("path-only rule matched query")
	}
	if v := rs.Evaluate([]Input{{Location: "path", Value: "evil"}}); v.Score != 5 {
		t.Error("path-only rule should match path")
	}
	if v := rs.Evaluate([]Input{{Location: "path", Value: "bad"}}); v.Score != 0 {
		t.Error("disabled rule matched")
	}
}

func TestParseRejectsBadRules(t *testing.T) {
	bad := map[string]string{
		"bad regex":  "rules:\n  - {id: a, pattern: '(', score: 1, enabled: true}",
		"no id":      "rules:\n  - {pattern: 'x', score: 1, enabled: true}",
		"dup id":     "rules:\n  - {id: a, pattern: 'x', score: 1}\n  - {id: a, pattern: 'y', score: 1}",
		"zero score": "rules:\n  - {id: a, pattern: 'x', score: 0}",
		"bad target": "rules:\n  - {id: a, pattern: 'x', score: 1, targets: [cookie]}",
		"bad yaml":   "rules: [",
		"empty file": "",
		"no rules":   "rules: []",
	}
	for name, y := range bad {
		if _, err := Parse([]byte(y)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

// realisticClean: ~30 inputs real users send. All must stay below the threshold.
// TestRealisticCleanInputs logs any that score 3-4 so rules can be tuned on purpose.
var realisticClean = []string{
	// names
	"O'Brien", "D'Souza", "O'Neil-Smith", "Dell'Acqua", "Ngozi O'Connor-Adebayo",
	// everyday sentences with SQL/HTML words
	"please select your size", "select a seat from the map", "drop me a line",
	"union jack flag for sale", "the script for act 2", "update: delivery delayed",
	"delete old photos from my phone", "insert coin to continue", "where is the table and chairs set",
	"rock 'n' roll", "can't login, it's broken", "1=1 is true in maths", "x or y = 2",
	"is 2+2=4 or 5?", "<3 thanks!", "5 < 10 and 10 > 5", "Q&A session at 3pm",
	"C:\\ drive full?", "50% off & free shipping", "my email: jane.doe@example.com",
	// URL passed as a query value (common in redirects / share links)
	"https://example.com/products?id=42&ref=home",
	"next=/account/settings",
	// forum post with a code snippet in plain text
	"how do I fix this? if (a < b) { return a; } else { return b; }",
	"In SQL you write SELECT name FROM users WHERE id = 1, right?",
	"my python: for i in range(10): print(i)",
	"use the onclick handler in react",
	"file path is docs/guide/intro.md",
}

func TestRealisticCleanInputs(t *testing.T) {
	rs := load(t)
	for _, in := range realisticClean {
		v := rs.Evaluate([]Input{{Location: "query", Value: in}})
		if v.Score >= threshold {
			t.Errorf("clean input %q blocked: score %d %v", in, v.Score, v.Matches)
		} else if v.Score >= 3 {
			t.Logf("BORDERLINE score=%d %v: %q", v.Score, v.Matches, in)
		}
	}
}

func TestLoginBypassesAreBlocked(t *testing.T) {
	rs := load(t)
	for _, p := range payloads.LoginBypasses {
		for _, v := range payloads.Variants(p) {
			body := rs.Evaluate([]Input{{Location: "body", Value: "username=" + v + "&password=x"}})
			query := rs.Evaluate([]Input{{Location: "query", Field: "username", Value: "username=" + v}})
			t.Logf("score body=%d query=%d %v %q", body.Score, query.Score, body.Matches, v)
			if body.Score < threshold || query.Score < threshold {
				t.Errorf("bypass not blocked: %q (body %d, query %d)", v, body.Score, query.Score)
			}
		}
	}
}

func TestProseWithQuotesAndDashesPasses(t *testing.T) {
	rs := load(t)
	for _, p := range payloads.ProseWithQuotesAndDashes {
		for _, v := range payloads.Variants(p) {
			for _, loc := range []string{"query", "body"} {
				r := rs.Evaluate([]Input{{Location: loc, Value: v}})
				if loc == "query" {
					t.Logf("score=%d %v %q", r.Score, r.Matches, v)
				}
				if r.Score >= threshold {
					t.Errorf("clean input blocked: %q in %s scored %d %v", v, loc, r.Score, r.Matches)
				}
			}
		}
	}
}

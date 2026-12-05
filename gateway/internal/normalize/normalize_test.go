package normalize

import "testing"

func TestNormalize(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain", "hello world", "hello world"},
		{"url decode", "%27%20OR%201%3D1", "' or 1=1"},
		{"double url decode", "%252e%252e%252fetc", "../etc"},
		{"triple url decode", "%25252e%25252e%25252f", "../"},
		{"html entity", "&#39; or 1=1", "' or 1=1"},
		{"html named entity", "&lt;script&gt;", "<script>"},
		{"entity then url", "%26lt%3Bscript%26gt%3B", "<script>"},
		{"lowercase", "UnIoN SeLeCt", "union select"},
		{"block comment split", "UN/**/ION SEL/* x */ECT", "union select"},
		{"multiline comment", "a/*\nline\n*/b", "ab"},
		{"whitespace collapse", "a \t\n  b", "a b"},
		{"plus is space", "a+b", "a b"},
		{"null byte removed", "../etc/passwd%00.png", "../etc/passwd.png"},
		{"backslash to slash", `..\..\windows`, "../../windows"},
		{"bad escape left alone", "100%", "100%"},
		{"bad hex left alone", "%zz", "%zz"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Normalize(tt.in); got != tt.want {
				t.Errorf("Normalize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// Normalising twice must not change the result again (stable canonical form).
func TestNormalizeIdempotentOnCleanOutput(t *testing.T) {
	for _, in := range []string{"hello", "a b c", "../x", "' or 1=1--"} {
		once := Normalize(in)
		if twice := Normalize(once); twice != once {
			t.Errorf("not idempotent: %q -> %q -> %q", in, once, twice)
		}
	}
}

func TestDecodeBombIsBounded(t *testing.T) {
	s := "%"
	for i := 0; i < 50; i++ {
		s = "%25" + s[1:]
	}
	_ = Normalize(s) // must return, not loop forever
}

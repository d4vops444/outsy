package places

import (
	"strings"
	"testing"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func TestNormalizeName(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, in, want string }{
		{"plain", "Cafe Central", "Cafe Central"},
		{"trim and collapse", "  Cafe   Central  ", "Cafe Central"},
		{"NFC from decomposed", "Cafe\u0301", "Caf\u00e9"},
		{"NFC already composed", "Caf\u00e9", "Caf\u00e9"},
		{"tab, newline, no-break space", "A\tB\nC\u00a0D", "A B C D"},
		{"line and paragraph separators", "\u2028a\u2029", "a"},
		{"NUL and escape removed", "a\x00b\x1bc", "abc"},
		{"zero-width space removed", "a\u200bb", "ab"},
		{"bidi override removed", "\u202eabc", "abc"},
		{"control between spaces leaves one space", "a \x00 b", "a b"},
		{"only junk", " \x00\u200b\t ", ""},
		{"Hangul filler is white space", "a\u3164b", "a b"},
		{"half-width and choseong fillers are white space", "a\uffa0\u115f\u1160b", "a b"},
		{"blank braille is white space", "\u2800a\u2800", "a"},
		{"accents and symbols stay", "Pra\u00e7a do Cora\u00e7\u00e3o \u2615", "Pra\u00e7a do Cora\u00e7\u00e3o \u2615"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := normalizeName(tc.in); got != tc.want {
				t.Errorf("normalizeName(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestNormalizeURL(t *testing.T) {
	t.Parallel()
	longPath := "https://example.com/" + strings.Repeat("a", MaxURLLen-len("https://example.com/"))
	tests := []struct {
		name, in, want string // want "" means refused
	}{
		// accepted, in canonical form
		{"plain", "https://example.com", "https://example.com"},
		{"path and query", "https://example.com/menu?lang=pt", "https://example.com/menu?lang=pt"},
		{"uppercase scheme and host", "HTTPS://Example.COM/Path", "https://example.com/Path"},
		{"fragment stripped", "https://example.com/a#top", "https://example.com/a"},
		{"fragment on the host stripped", "https://example.com#top", "https://example.com"},
		{"trimmed", "  https://example.com/  ", "https://example.com/"},
		{"subdomains", "https://www.sub.example.co.uk/a/b/", "https://www.sub.example.co.uk/a/b/"},
		{"percent-encoded path stays encoded", "https://example.com/caf%C3%A9", "https://example.com/caf%C3%A9"},
		{"punycode host", "https://xn--nxasmq6b.example/", "https://xn--nxasmq6b.example/"},
		{"exactly the maximum length", longPath, longPath},

		// scheme
		{"http", "http://example.com", ""},
		{"javascript", "javascript:alert(1)", ""},
		{"javascript uppercase", "JAVASCRIPT:alert(1)", ""},
		{"data", "data:text/html,x", ""},
		{"ftp", "ftp://example.com", ""},
		{"scheme-relative", "//example.com", ""},
		{"no scheme", "example.com", ""},
		{"opaque", "https:example.com", ""},
		{"empty", "", ""},
		{"spaces only", "   ", ""},

		// userinfo, host, port
		{"userinfo", "https://user@example.com", ""},
		{"userinfo with password", "https://user:pw@example.com", ""},
		{"host hidden after userinfo", "https://example.com@evil.example", ""},
		{"backslash trick", `https://example.com\@evil.example`, ""},
		{"no host", "https:///path", ""},
		{"scheme only", "https://", ""},
		{"localhost", "https://localhost", ""},
		{"single label", "https://intranet/", ""},
		{"IPv4", "https://127.0.0.1", ""},
		{"IPv4 with path", "https://1.2.3.4/x", ""},
		{"IPv4 hex", "https://0x7f.0.0.1", ""},
		{"hex in the last label", "https://0x7f.0.0.0x1/", ""},
		{"hex last label, dotted decimal before", "https://1.2.3.0xa/", ""},
		{"IPv4 with a hex last label", "https://127.0.0.1.0xff/", ""},
		{"hex last label 0xff", "https://example.0xff", ""},
		{"exponent-like last label", "https://example.1e3", ""},
		{"exponent-like single label", "https://1e3.1e3/", ""},
		{"last label starts with a digit", "https://example.9com", ""},
		{"last label is a hyphenated number", "https://example.1-2", ""},
		{"last label starting with x is fine", "https://example.xyz", "https://example.xyz"},
		{"digits inside earlier labels are fine", "https://1password.example.com/", "https://1password.example.com/"},
		{"IPv6", "https://[::1]/", ""},
		{"port", "https://example.com:8080", ""},
		{"port 443", "https://example.com:443", ""},
		{"empty port", "https://example.com:", ""},
		{"IDN not as punycode", "https://b\u00fccher.example", ""},
		{"trailing dot", "https://example.com./", ""},
		{"label starts with hyphen", "https://-bad.example", ""},
		{"underscore in host", "https://exa_mple.com", ""},
		{"empty label", "https://example..com", ""},
		{"label of 64", "https://" + strings.Repeat("a", 64) + ".example", ""},
		{"space in host", "https://exa mple.com", ""},

		// control characters and non-ASCII
		{"tab inside", "https://example.com/a\tb", ""},
		{"newline inside", "https://example.com/a\nb", ""},
		{"NUL inside", "https://example.com/a\x00b", ""},
		{"percent-encoded NUL in the path", "https://example.com/%00", ""},
		{"percent-encoded newline in the query", "https://example.com/?q=%0a", ""},
		{"broken escape in the query", "https://example.com/?q=%zz", ""},
		{"broken escape in the path", "https://example.com/%zz", ""},
		{"non-ASCII path", "https://example.com/caf\u00e9", ""},

		// length
		{"one byte over the maximum", longPath + "a", ""},
		{"very long", "https://example.com/" + strings.Repeat("a", 100_000), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := NormalizeURL(tc.in)
			if ok != (tc.want != "") || got != tc.want {
				t.Errorf("NormalizeURL(%.60q) = %.60q, %v; want %.60q", tc.in, got, ok, tc.want)
			}
		})
	}
}

func FuzzNormalizeURL(f *testing.F) {
	for _, s := range []string{"https://example.com/a#b", "HTTPS://Example.COM", "javascript:x", "https://u@x.co", "https://[::1]"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out, ok := NormalizeURL(s)
		if !ok {
			return
		}
		if !strings.HasPrefix(out, "https://") || strings.ContainsAny(out, "# \t\r\n") {
			t.Fatalf("unsafe output %q", out)
		}
		if again, ok := NormalizeURL(out); !ok || again != out {
			t.Fatalf("not idempotent: %q -> %q", out, again)
		}
	})
}

func FuzzNormalizeName(f *testing.F) {
	for _, s := range []string{"Cafe\u0301 ", "a\x00b", "\u202eabc", "  "} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := normalizeName(s)
		if !norm.NFC.IsNormalString(out) || out != strings.TrimSpace(out) || normalizeName(out) != out {
			t.Fatalf("not normalised: %q", out)
		}
		for _, r := range out {
			if (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) || (unicode.IsSpace(r) && r != ' ') || isBlankLike(r) {
				t.Fatalf("forbidden rune %U in %q", r, out)
			}
		}
		if strings.Contains(out, "  ") {
			t.Fatalf("double space in %q", out)
		}
	})
}

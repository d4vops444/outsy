package places

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	// MaxNameRunes: a business or place name is a few words; the longest real ones are far below
	// this. A longer "name" is an address or a description pasted in the wrong field, and cutting
	// it would store junk, so the record is rejected instead of truncated.
	MaxNameRunes = 200
	// MaxURLLen is the usual practical limit of a URL (2048), in bytes.
	MaxURLLen = 2048
)

// normalizeName returns s as NFC, with every run of white space (tab, newline, no-break space,
// ...) collapsed into one space, no leading or trailing space, and every control and format
// character removed (Cc and Cf: NUL, escape, zero-width characters including the joiner, bidi
// overrides). The few characters that only draw blank space (isBlankLike) count as white space.
// shortcut: removing Cf also removes the zero-width joiner, so a name with an emoji sequence loses
// the joins; upgrade if a real name needs it.
func normalizeName(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case unicode.IsSpace(r) || isBlankLike(r):
			space = true
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
		default:
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		}
	}
	return norm.NFC.String(b.String())
}

// isBlankLike: characters that are not white space for Unicode but draw nothing (the Hangul
// fillers, which are letters, and the blank braille pattern). Left alone, a name made of them
// looks empty but is not.
func isBlankLike(r rune) bool {
	switch r {
	case '\u115f', '\u1160', '\u2800', '\u3164', '\uffa0':
		return true
	}
	return false
}

// isLetterOrNumber: a name needs at least one such character; marks, punctuation and symbols
// alone are no name.
func isLetterOrNumber(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

var hostRE = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// NormalizeURL returns the https URL in canonical form (lower-case scheme and host, no fragment)
// and true, or "" and false. It accepts only:
//   - printable ASCII (no control character, no space; a non-ASCII host must come as punycode and
//     a non-ASCII path percent-encoded), at most MaxURLLen bytes;
//   - the https scheme (any case), no userinfo, no explicit port, no opaque form;
//   - a DNS host with at least one dot whose last label STARTS with a letter (a TLD never starts
//     with a digit; "xn--" starts with a letter), so "localhost", single labels and IP addresses in
//     any notation (dotted, shortened, hex such as 0x7f.0.0.0x1) are refused;
//   - no control character once the path and the query are percent-decoded.
//
// This is not an SSRF filter: names that resolve to internal addresses (*.localhost, wildcard DNS
// pointing at 127.0.0.1) pass. Anything that fetches the URL must check the resolved IP and the
// allowed domains itself.
//
// The website is NOT stored by the schema (plan 56, decision D6: it is personal data for private
// lodging), so nothing calls this on the way to the database today. It is a pure function, ready
// for when website_url exists.
func NormalizeURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > MaxURLLen {
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] <= 0x20 || raw[i] >= 0x7f {
			return "", false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.Host != u.Hostname() {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	last := host[strings.LastIndexByte(host, '.')+1:]
	// hostRE runs before last[0] is read, so last is not empty there.
	if len(host) > 253 || !hostRE.MatchString(host) || last[0] < 'a' || last[0] > 'z' {
		return "", false
	}
	query, err := url.QueryUnescape(u.RawQuery)
	if err != nil || strings.ContainsFunc(u.Path+query, unicode.IsControl) {
		return "", false
	}
	u.Host, u.Fragment, u.RawFragment = host, "", ""
	out := u.String()
	if len(out) > MaxURLLen {
		return "", false
	}
	return out, true
}

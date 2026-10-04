package checks

import (
	"net/url"
	"regexp"
	"strings"
)

// Link is a markdown link target and its 1-based line.
type Link struct {
	Target string
	Line   int
}

var (
	fenceRe        = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	inlineLinkRe   = regexp.MustCompile(`!?\[(?:[^\[\]]|\[[^\]]*\])*\]\(\s*(?:<([^>]*)>|([^)\s]+))(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)`)
	referenceDefRe = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:\s*(?:<([^>]*)>|(\S+))`)
	schemeRe       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	queryOrFragRe  = regexp.MustCompile(`[?#].*$`)
)

// MarkdownLinks returns inline links, images and reference definitions outside fenced code and
// code spans.
func MarkdownLinks(text string) []Link {
	var links []Link
	fence := ""
	for i, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		marker := ""
		if m := fenceRe.FindStringSubmatch(raw); m != nil {
			marker = m[1]
		}
		if fence != "" {
			if marker != "" && marker[0] == fence[0] && len(marker) >= len(fence) {
				fence = ""
			}
			continue
		}
		if marker != "" {
			fence = marker
			continue
		}
		line := blankCodeSpans(raw)
		for _, m := range inlineLinkRe.FindAllStringSubmatch(line, -1) {
			links = append(links, Link{Target: m[1] + m[2], Line: i + 1})
		}
		if m := referenceDefRe.FindStringSubmatch(line); m != nil {
			links = append(links, Link{Target: m[1] + m[2], Line: i + 1})
		}
	}
	return links
}

// blankCodeSpans replaces each code span (a backtick run closed by the next run of the same length,
// non-empty content) with spaces.
func blankCodeSpans(line string) string {
	b := []byte(line)
	runEnd := func(at int) int {
		for at < len(b) && b[at] == '`' {
			at++
		}
		return at
	}
	for i := 0; i < len(b); {
		if b[i] != '`' {
			i++
			continue
		}
		open := runEnd(i)
		closeEnd := -1
		for k := open; k < len(b); {
			if b[k] != '`' {
				k++
				continue
			}
			end := runEnd(k)
			if end-k == open-i {
				closeEnd = end
				break
			}
			k = end
		}
		if closeEnd < 0 {
			i = open
			continue
		}
		for x := i; x < closeEnd; x++ {
			b[x] = ' '
		}
		i = closeEnd
	}
	return string(b)
}

// LocalTarget is the repo path a link points at; ok is false for a URL, a bare anchor or an empty
// target.
func LocalTarget(target string) (string, bool) {
	t := strings.TrimSpace(target)
	if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") || schemeRe.MatchString(t) {
		return "", false
	}
	bare := queryOrFragRe.ReplaceAllString(t, "")
	if bare == "" {
		return "", false
	}
	if decoded, err := url.PathUnescape(bare); err == nil {
		return decoded, true
	}
	return bare, true
}

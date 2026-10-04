package checks

import (
	"fmt"
	"strings"
)

// FormatReport renders findings in the kit's FAIL / what / fix shape, then a count line.
func FormatReport(findings []Finding) string {
	var b strings.Builder
	for _, f := range findings {
		fmt.Fprintf(&b, "FAIL  docs %s  %s:%d\n      what: %s\n      fix:  %s\n", f.Check, f.Path, f.Line, f.What, f.Fix)
	}
	fmt.Fprintf(&b, "docs check: %d finding(s)", len(findings))
	return b.String()
}

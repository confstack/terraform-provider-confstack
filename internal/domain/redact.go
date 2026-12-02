package domain

import (
	"sort"
	"strings"
)

// RedactValues replaces every occurrence of each non-empty secret value in msg with "(sensitive)".
// Longer values take precedence so a secret that contains another secret is redacted whole.
// Over-redaction is accepted: it can hide unrelated text but never disclose a secret.
func RedactValues(msg string, secrets []string) string {
	values := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if s != "" {
			values = append(values, s)
		}
	}
	if len(values) == 0 {
		return msg
	}
	sort.SliceStable(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	// A single Replacer pass never re-scans its own output, so a short secret cannot match
	// inside an already-inserted "(sensitive)". At a given position, earlier (longer) pairs win.
	pairs := make([]string, 0, 2*len(values))
	for _, v := range values {
		pairs = append(pairs, v, "(sensitive)")
	}
	return strings.NewReplacer(pairs...).Replace(msg)
}

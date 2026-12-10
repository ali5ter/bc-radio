package config

import (
	"fmt"
	"strings"
)

// entry is one parsed `key = value` line with its 1-based line number,
// which is what makes an error point at the offending line.
type entry struct {
	key   string
	value string
	line  int
}

// parse reads a btop-flavoured configuration file: one `key = value` per
// line, whole-line # comments and blank lines skipped, surrounding
// whitespace trimmed. A value keeps everything right of the first '=' —
// a '#' inside a value is content, not a comment. Duplicate keys are an
// error: a last-one-wins file reads the same as a broken one, and this
// format's whole promise is that what you see is what runs.
func parse(data []byte) ([]entry, error) {
	var out []entry
	seen := make(map[string]int)
	for i, raw := range strings.Split(string(data), "\n") {
		n := i + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected key = value, got %q", n, line)
		}
		key := strings.TrimSpace(k)
		if key == "" {
			return nil, fmt.Errorf("line %d: no key left of the '='", n)
		}
		if prev, dup := seen[key]; dup {
			return nil, fmt.Errorf("line %d: duplicate key %q (first set on line %d)", n, key, prev)
		}
		seen[key] = n
		out = append(out, entry{key: key, value: strings.TrimSpace(v), line: n})
	}
	return out, nil
}

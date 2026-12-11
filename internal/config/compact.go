package config

import (
	"os"
	"strconv"
	"strings"
)

// DefaultAutoCompactTokens is the context size at which a conversation is
// summarised when no setting names another.
const DefaultAutoCompactTokens = 400_000

// AutoCompactThreshold is the context size, in tokens, at which a
// conversation is compacted; 0 means auto-compaction is off.
//
// It reads the settings files on every call, so `/autocompact` and
// `onlybash config set autoCompact…` reach a running daemon without a
// restart. ONLYBASH_AUTOCOMPACT_TOKENS wins over the files ("0" or "off"
// disables).
func AutoCompactThreshold() int {
	if v := strings.TrimSpace(os.Getenv("ONLYBASH_AUTOCOMPACT_TOKENS")); v != "" {
		if strings.EqualFold(v, "off") || strings.EqualFold(v, "false") {
			return 0
		}
		if n, err := ParseTokens(v); err == nil {
			return n
		}
	}
	st, err := LoadSettings()
	if err != nil {
		return DefaultAutoCompactTokens
	}
	if st.AutoCompact != nil && !*st.AutoCompact {
		return 0
	}
	if st.AutoCompactTokens > 0 {
		return st.AutoCompactTokens
	}
	return DefaultAutoCompactTokens
}

// ParseTokens reads a token count such as "400000", "400k" or "1.5m".
func ParseTokens(s string) (int, error) {
	s = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "_", "")))
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "k"):
		mult, s = 1e3, strings.TrimSuffix(s, "k")
	case strings.HasSuffix(s, "m"):
		mult, s = 1e6, strings.TrimSuffix(s, "m")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0, strconv.ErrSyntax
	}
	return int(f * mult), nil
}

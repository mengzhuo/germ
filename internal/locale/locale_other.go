//go:build !windows

package locale

import (
	"os"
	"strings"
)

// System returns the language Germ should start in, from the environment's
// locale: "zh" for a Chinese one, else "en".
func System() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {
			if strings.HasPrefix(strings.ToLower(v), "zh") {
				return "zh"
			}
			return "en"
		}
	}
	return "en"
}

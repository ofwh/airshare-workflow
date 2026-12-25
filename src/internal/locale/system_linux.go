package locale

import (
	"os"
	"strings"
)

func systemChinese() bool {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(key); value != "" {
			code, _, _ := strings.Cut(strings.ToLower(value), ".")
			return code == "zh" || strings.HasPrefix(code, "zh_") || strings.HasPrefix(code, "zh-")
		}
	}
	return false
}

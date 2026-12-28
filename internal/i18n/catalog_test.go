package i18n

import (
	"testing"

	"github.com/11ximi/lite-kit/i18n/i18ncheck"
)

func TestCatalogCompleteAndClean(t *testing.T) {
	i18ncheck.CheckCatalog(t, i18ncheck.Options{
		Dirs:         []string{"../.."},
		Translations: zhCN,
		MinKeys:      30,
		ExtraKeys: []string{
			"just now", "a minute ago", "%d minutes ago",
			"an hour ago", "%d hours ago", "yesterday", "%d days ago",
		},
	})
}

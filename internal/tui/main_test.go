package tui

import (
	"os"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

func TestMain(m *testing.M) {
	syncSnapshotWrites = true
	if err := os.Setenv("QG_LANG", "pt"); err != nil {
		panic(err)
	}
	i18n.SetLanguage(i18n.PTBR)
	os.Exit(m.Run())
}

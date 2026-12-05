//go:build windows

package update

import "testing"

func stubRandomStagingSuffix(t *testing.T, suffix string) {
	t.Helper()
	original := randomStagingSuffix
	randomStagingSuffix = func() (string, error) { return suffix, nil }
	t.Cleanup(func() { randomStagingSuffix = original })
}

//go:build linux

package sandbox

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLandlockProfileDeniesWriteOutsideWriteRoots(t *testing.T) {
	if _, err := queryLandlockABI(); err != nil {
		t.Skipf("landlock unavailable: %v", err)
	}
	allowed := t.TempDir()
	target := filepath.Join(t.TempDir(), "probe.txt")
	baseEnv := []string{probeEnvTarget + "=" + target, probeEnvAllowed + "=" + allowed}
	out, err := runProbeChild(t, "landlock-probe", append(baseEnv, probeEnvControl+"=1"))
	if err != nil || !strings.Contains(out, "control-write-ok") {
		t.Fatalf("control write must succeed without a profile: err=%v out=%s", err, out)
	}
	out, err = runProbeChild(t, "landlock-apply", baseEnv)
	if err != nil || !strings.Contains(out, "write-denied") {
		t.Fatalf("write outside write roots must be denied: err=%v out=%s", err, out)
	}
}

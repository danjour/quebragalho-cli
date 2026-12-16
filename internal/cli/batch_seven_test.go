package cli

import (
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
)

func TestBatchSevenPermissionFlagNames(t *testing.T) {
	for _, flag := range []string{"--dangerously-skip-permissions", "--skip-permissions-unsafe", "--yolo"} {
		t.Run(flag, func(t *testing.T) {
			opts, _, err := parseExecArgs([]string{flag, "-p", "test"})
			if err != nil || !opts.skipPermissionsUnsafe {
				t.Fatalf("parse %s: %+v %v", flag, opts, err)
			}
			_, _, err = parseExecArgs([]string{flag, "--plan", "-p", "test"})
			if err == nil || !strings.Contains(err.Error(), "--dangerously-skip-permissions") {
				t.Fatalf("plan conflict: %v", err)
			}
			if got := captureTUIOptions(t, flag).PermissionMode; got != agent.PermissionModeUnsafe {
				t.Errorf("%s: mode = %s, want unsafe", flag, got)
			}
		})
	}
}

func TestExecYoloAfterDoubleDashIsPromptText(t *testing.T) {
	opts, _, err := parseExecArgs([]string{"--", "--yolo"})
	if err != nil || opts.skipPermissionsUnsafe || strings.Join(opts.promptParts, " ") != "--yolo" {
		t.Fatalf("prompt = %q, unsafe = %t, err = %v", opts.promptParts, opts.skipPermissionsUnsafe, err)
	}
}

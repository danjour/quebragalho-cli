package cli

import (
	"bytes"
	"io"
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
			if err == nil || !strings.Contains(err.Error(), flag) || !strings.Contains(err.Error(), "--plan") {
				t.Fatalf("plan conflict: %v", err)
			}
			if got := captureTUIOptions(t, flag).PermissionMode; got != agent.PermissionModeUnsafe {
				t.Errorf("%s: mode = %s, want unsafe", flag, got)
			}
		})
	}
}

func TestYoloRootErrorsUseEnteredFlag(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--yolo", "test"}, "qg exec --yolo -p"},
		{[]string{"--yolo", "test", "--add-dir", "."}, "follow --yolo"},
	} {
		var stderr bytes.Buffer
		if code := Run(tc.args, io.Discard, &stderr); code == 0 || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("qg %v: exit %d, stderr = %q, want %q", tc.args, code, stderr.String(), tc.want)
		}
	}
}

func TestYoloHelpIdentifiesAlias(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"exec", "--help"}} {
		var stdout bytes.Buffer
		if code := Run(args, &stdout, io.Discard); code != 0 || !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), "--yolo Alias de --dangerously-skip-permissions") {
			t.Errorf("qg %v: exit %d, missing --yolo alias in %q", args, code, stdout.String())
		}
	}
}

func TestExecYoloAfterDoubleDashIsPromptText(t *testing.T) {
	opts, _, err := parseExecArgs([]string{"--", "--yolo"})
	if err != nil || opts.skipPermissionsUnsafe || strings.Join(opts.promptParts, " ") != "--yolo" {
		t.Fatalf("prompt = %q, unsafe = %t, err = %v", opts.promptParts, opts.skipPermissionsUnsafe, err)
	}
}

//go:build linux || darwin

package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestReadFileReopenDoesNotFollowSwappedParentOutsideWorkspace(t *testing.T) {
	for name, args := range map[string]map[string]any{
		"byte-mode":  {"byte_offset": 0, "byte_limit": 1},
		"line-range": {"offset": 1, "limit": 1},
	} {
		t.Run(name, func(t *testing.T) {
			runReadFileReopenSwapTest(t, args)
		})
	}
}

func runReadFileReopenSwapTest(t *testing.T, args map[string]any) {
	t.Helper()
	root := t.TempDir()
	realDirectory := filepath.Join(root, "real")
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(realDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	fifoPath := filepath.Join(realDirectory, "target.txt")
	if err := unix.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("Mkfifo: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outside, "target.txt"), []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	args["path"] = "real/target.txt"
	resultCh := make(chan Result, 1)
	go func() {
		resultCh <- NewScopedReadFileTool(root, nil).Run(context.Background(), args)
	}()

	type writerResult struct {
		file *os.File
		err  error
	}
	writerCh := make(chan writerResult, 1)
	go func() {
		file, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
		writerCh <- writerResult{file: file, err: err}
	}()
	var writer *os.File
	select {
	case opened := <-writerCh:
		if opened.err != nil {
			t.Fatalf("open fifo writer: %v", opened.err)
		}
		writer = opened.file
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for read_file to open the fifo")
	}

	originalDirectory := realDirectory + "-original"
	if err := os.Rename(realDirectory, originalDirectory); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, realDirectory); err != nil {
		_, _ = writer.WriteString("x\n")
		_ = writer.Close()
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := writer.WriteString("x\n"); err != nil {
		t.Fatalf("write fifo: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close fifo writer: %v", err)
	}

	select {
	case result := <-resultCh:
		if result.Status != StatusError {
			t.Fatalf("swapped read status = %s, want error: %s", result.Status, result.Output)
		}
		if strings.Contains(result.Output, "secret") {
			t.Fatalf("swapped read leaked outside content: %q", result.Output)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for read_file")
	}
}

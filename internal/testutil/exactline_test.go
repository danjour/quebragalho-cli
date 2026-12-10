package testutil

import "testing"

func TestHasExactLine(t *testing.T) {
	deniedOutput := "NETWORK_PROBE_ATTEMPT\nTraceback (most recent call last):\n  File \"<string>\", line 1, in <module>\n    print('NETWORK_PROBE_CONNECTED', flush=True)\nPermissionError: [Errno 1] Operation not permitted\n"
	if HasExactLine(deniedOutput, "NETWORK_PROBE_CONNECTED") {
		t.Fatal("traceback source must not count as the connected marker")
	}
	if !HasExactLine(deniedOutput, "NETWORK_PROBE_ATTEMPT") {
		t.Fatal("an exact attempt marker line must count")
	}
	if !HasExactLine("prefix\n  NETWORK_PROBE_CONNECTED\r\nsuffix", "NETWORK_PROBE_CONNECTED") {
		t.Fatal("surrounding whitespace on the marker line must be ignored")
	}
}

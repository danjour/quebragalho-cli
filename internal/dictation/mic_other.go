//go:build !darwin && !windows

package dictation

import "errors"

// errNoNativeMic: this build has no in-process capture (Linux, Termux).
var errNoNativeMic = errors.New("no native microphone capture on this platform")

func openNativeMic(sampleRate int) (micStream, error) {
	return nil, errNoNativeMic
}

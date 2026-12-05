//go:build !darwin && !windows

package dictation

import "errors"

var errNoNativeMic = errors.New("no native microphone capture on this platform")

func openNativeMic(sampleRate int) (micStream, error) {
	return nil, errNoNativeMic
}

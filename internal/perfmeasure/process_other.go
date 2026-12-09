//go:build !darwin && !linux && !windows

package perfmeasure

import "errors"

func ReadProcess() (Process, error) {
	return Process{}, errors.New("process sampling is available on macOS, Linux and Windows")
}

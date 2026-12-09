package perfmeasure

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

func ReadProcess() (Process, error) {
	data, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return Process{}, err
	}
	var virtual, resident uint64
	if _, err := fmt.Sscan(string(data), &virtual, &resident); err != nil {
		return Process{}, err
	}
	var usage unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &usage); err != nil {
		return Process{}, err
	}
	return Process{resident * uint64(os.Getpagesize()), "RSS (/proc/self/statm)", time.Duration(unix.TimevalToNsec(usage.Utime) + unix.TimevalToNsec(usage.Stime))}, nil
}

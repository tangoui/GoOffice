//go:build !darwin && !windows && !linux

package policy

func Load() (Rules, error) {
	return Rules{}, nil
}

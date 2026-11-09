//go:build !linux

package mount

import "errors"

// Available is false off Linux: archives are extracted to the cache instead.
func Available() bool { return false }

// Cleanup does nothing off Linux: nothing is ever mounted.
func Cleanup() {}

func Squash(string) (string, func(), error) {
	return "", nil, errors.New("mounting is only supported on Linux")
}

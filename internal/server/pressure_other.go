//go:build !darwin

package server

import "errors"

// hostMemoryPressure is read on macOS only, the one backend with a balloon.
func hostMemoryPressure() (int, error) { return 0, errors.ErrUnsupported }

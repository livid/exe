//go:build !linux

package darkroom

// No memory ceiling outside Linux: the encode runs at low priority.
func capped(unit, name string, args []string) (string, []string) { return name, args }

func stopScopes(string) {}

func capReady() bool { return false }

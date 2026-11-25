package server

import "syscall"

// hostMemoryPressure is macOS's memory pressure level: 1 normal, 2 warn,
// 4 critical, as Activity Monitor's Memory Pressure graph shows it.
func hostMemoryPressure() (int, error) {
	v, err := syscall.SysctlUint32("kern.memorystatus_vm_pressure_level")
	return int(v), err
}

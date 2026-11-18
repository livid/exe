package hostmon

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The processor's power comes from RAPL, the energy counters Intel's and
// AMD's processors keep for each package, which the kernel's intel_rapl
// driver gives under powercap for both makers. Since the PLATYPUS attack
// (CVE-2020-8694) the kernel lets only root read them, so the daemon
// reads them only where the machine was set to let it — `exe setup`
// offers the rule (RAPLRule) — and gives no power figure elsewhere. The
// GB10 and other Arm systems keep no such counter.
type raplZone struct {
	energy string // the package's energy_uj
	wrap   uint64 // its max_energy_range_uj, where it goes back to 0
}

var raplOnce sync.Once
var raplZones []raplZone
var raplLimit float64

// findRAPL finds each processor package's zone under a sysfs root
// (class/powercap/intel-rapl:N, named package-N): not psys, a whole
// laptop's, nor a package's subzones (core, uncore, dram), which it
// counts already or which are not the processor's. The limit is the sum
// of the packages' long-term limits (PL1), in watts.
func findRAPL(root string) (zones []raplZone, limit float64) {
	dirs, _ := filepath.Glob(root + "/class/powercap/intel-rapl:*")
	sort.Strings(dirs)
	for _, d := range dirs {
		if strings.Count(filepath.Base(d), ":") != 1 || !strings.HasPrefix(readTrim(d+"/name"), "package-") {
			continue
		}
		wrap, _ := strconv.ParseUint(readTrim(d+"/max_energy_range_uj"), 10, 64)
		zones = append(zones, raplZone{energy: d + "/energy_uj", wrap: wrap})
		for i := 0; ; i++ {
			name := readTrim(d + "/constraint_" + strconv.Itoa(i) + "_name")
			if name == "" {
				break
			}
			if name == "long_term" {
				uw, _ := strconv.ParseUint(readTrim(d+"/constraint_"+strconv.Itoa(i)+"_power_limit_uw"), 10, 64)
				limit += float64(uw) / 1e6
			}
		}
	}
	return zones, limit
}

// readEnergy reads each package's counter: none at all (nil) when one of
// them cannot be read, as a sum short of a package would be no figure.
func readEnergy(zones []raplZone) map[string][2]uint64 {
	if len(zones) == 0 {
		return nil
	}
	out := make(map[string][2]uint64, len(zones))
	for _, z := range zones {
		b, err := os.ReadFile(z.energy)
		if err != nil {
			return nil
		}
		v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		if err != nil {
			return nil
		}
		out[z.energy] = [2]uint64{v, z.wrap}
	}
	return out
}

// RAPLAccess says how many processor packages keep RAPL counters on this
// machine, and whether this user can read every one of them: what `exe
// setup` asks to fix. No packages on a machine that is not Linux, or whose
// processor keeps none.
func RAPLAccess() (packages int, readable bool) {
	zones, _ := findRAPL("/sys")
	return len(zones), readEnergy(zones) != nil
}

// RAPLRulePath is where the rule that lets a group read the counters goes.
const RAPLRulePath = "/etc/udev/rules.d/60-exe-rapl.rules"

// raplGroup is a group name that may stand in the rule as it is.
var raplGroup = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// RAPLRule is that rule's text for a group: as the kernel makes each
// powercap zone, at boot or when udev is asked again, the zone's counter
// goes to the group to read. "" for a name the rule cannot carry.
func RAPLRule(group string) string {
	if !raplGroup.MatchString(group) {
		return ""
	}
	return "# exe: lets the group " + group + " read the CPU's energy counters, so Activity Monitor can show its power.\n" +
		"# Written by `exe setup power`. Delete this file to take it back.\n" +
		`SUBSYSTEM=="powercap", KERNEL=="intel-rapl:*", RUN+="/bin/chgrp ` + group + ` /sys%p/energy_uj", RUN+="/bin/chmod g+r /sys%p/energy_uj"` + "\n"
}

// readTrim is a small file's text, without the line's end.
func readTrim(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

//go:build !unix

package ui

import (
	"runtime/metrics"
	"time"
)

// cpuTime is the Go runtime's estimate of the CPU time spent on Go code and its garbage
// collector. shortcut: it misses time in C (the GPU driver), read the OS's figure if it matters on Windows.
func cpuTime() time.Duration {
	s := []metrics.Sample{{Name: "/cpu/classes/user:cpu-seconds"}, {Name: "/cpu/classes/gc/total:cpu-seconds"}}
	metrics.Read(s)
	return time.Duration((s[0].Value.Float64() + s[1].Value.Float64()) * float64(time.Second))
}

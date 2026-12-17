//go:build windows

package main

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Download / file-transfer detection.
//
// Windows keeps a byte counter per network interface. Sampling the total once every few
// seconds and looking at the difference tells us whether the machine is pulling data right
// now, which is what "stay awake while a download is running" needs. No hooking, no driver,
// no per-process scanning: one call, a handful of bytes, and only while the switch is on.
//
// MIB_IF_ROW2 is the documented layout (netioapi.h). If the struct does not come out at the
// documented size on some build, the sampler reports itself unsupported instead of reading
// numbers from the wrong offsets.

var (
	iphlpapi             = windows.NewLazySystemDLL("iphlpapi.dll")
	pGetIfTable2         = iphlpapi.NewProc("GetIfTable2")
	pFreeMibTable        = iphlpapi.NewProc("FreeMibTable")
	netSampleUnsupported bool
	netSampleOnce        sync.Once
	netSampleMu          sync.Mutex
	netSampleLastIn      uint64
	netSampleLastOut     uint64
	netSampleAt          time.Time
)

// netCountersOK checks the struct layout once, against the size Windows documents.
func netCountersOK() bool {
	netSampleOnce.Do(func() {
		if unsafe.Sizeof(mibIfRow2{}) != mibIfRow2Size || unsafe.Offsetof(mibIfTable2{}.Table) != 8 ||
			unsafe.Offsetof(mibIfRow2{}.InOctets) != mibIfInOctetsOffset {
			netSampleUnsupported = true
			logf("transfer detection off: MIB_IF_ROW2 layout is %d bytes (expected %d)", unsafe.Sizeof(mibIfRow2{}), mibIfRow2Size)
		}
	})
	return !netSampleUnsupported
}

// totalOctets sums the received and sent bytes over every interface except loopback. A file
// transfer counts in both directions: pulling a file down and pushing one out are both work
// the PC must stay awake for.
func totalOctets() (in, out uint64, ok bool) {
	if !netCountersOK() {
		return 0, 0, false
	}
	var table *mibIfTable2
	r, _, _ := pGetIfTable2.Call(uintptr(unsafe.Pointer(&table)))
	if r != 0 || table == nil {
		return 0, 0, false
	}
	defer pFreeMibTable.Call(uintptr(unsafe.Pointer(table)))
	n := int(table.NumEntries)
	if n <= 0 {
		return 0, 0, false
	}
	rows := unsafe.Slice(&table.Table[0], n)
	for i := range rows {
		if rows[i].Type == ifTypeLoopback {
			continue
		}
		in += rows[i].InOctets
		out += rows[i].OutOctets
	}
	return in, out, true
}

// netRateBps returns the busier direction in bytes per second since the previous call, or -1
// when the numbers cannot be read (first call, counter reset, unsupported layout).
func netRateBps() float64 {
	netSampleMu.Lock()
	defer netSampleMu.Unlock()
	now := time.Now()
	in, out, ok := totalOctets()
	if !ok {
		return -1
	}
	prevIn, prevOut, prevAt := netSampleLastIn, netSampleLastOut, netSampleAt
	netSampleLastIn, netSampleLastOut, netSampleAt = in, out, now
	if prevAt.IsZero() || in < prevIn || out < prevOut {
		return -1
	}
	dt := now.Sub(prevAt).Seconds()
	if dt <= 0 {
		return -1
	}
	down := float64(in-prevIn) / dt
	up := float64(out-prevOut) / dt
	if up > down {
		return up
	}
	return down
}

// resetNetSample forgets the last reading, so switching the feature on starts clean.
func resetNetSample() {
	netSampleMu.Lock()
	netSampleLastIn, netSampleLastOut, netSampleAt = 0, 0, time.Time{}
	netSampleMu.Unlock()
}

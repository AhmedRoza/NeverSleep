package main

import (
	"encoding/binary"
	"sort"
	"strings"
)

// Device is one connected piece of hardware, as the window lists it.
type Device struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`    // audio, mouse, keyboard, usb, bt, phone, other
	Battery int    `json:"battery"` // percent, -1 when Windows does not report one
}

// rawDevice is what SetupAPI reports before filtering.
type rawDevice struct {
	Name     string // friendly name, else device description
	Class    string // SPDRP_CLASS, e.g. "Mouse", "AudioEndpoint"
	Instance string // device instance id, e.g. "USB\VID_046D&PID_C52B\..."
	Battery  int    // percent from the Bluetooth battery device property, -1 unknown
}

var kindOrder = map[string]int{"audio": 0, "mouse": 1, "keyboard": 2, "usb": 3, "bt": 4, "phone": 5, "other": 6}

// noiseNames are generic containers Windows reports as devices; they say nothing about
// what the user plugged in, so they are left out.
var noiseNames = []string{
	"usb root hub", "generic usb hub", "usb composite device", "usb hub",
	"microsoft bluetooth enumerator", "microsoft bluetooth le enumerator",
	"root hub", "superspeed hub",
	"host controller", "usb input device", "usb mass storage", "attached scsi",
	"touchpad", "touch pad", "touch screen", "touchscreen", "precision touch",
	"wireless bluetooth", "bluetooth radio", "bluetooth adapter", "generic bluetooth",
	"rfcomm", "avrcp", "serial over bluetooth", "vendor-defined", "consumer control",
	"system controller", "hid-compliant device", "enhanced host", "composite",
}

func isNoise(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return true
	}
	for _, bad := range noiseNames {
		if strings.Contains(n, strings.ToLower(bad)) {
			return true
		}
	}
	return false
}

// classifyDevice decides whether a present device is something the user plugged in or paired,
// and which group it belongs to. Only devices that arrive over USB or Bluetooth are listed:
// the laptop's own speakers, microphone, touchpad, keyboard, controllers and protocol entries
// are dropped. A Bluetooth device is listed once, from its own "DEV_" node, never from its
// profile nodes (Hands-Free, A2DP, AVRCP, serial).
func classifyDevice(r rawDevice) (Device, bool) {
	name := strings.TrimSpace(r.Name)
	if isNoise(name) {
		return Device{}, false
	}
	cls := strings.ToLower(strings.TrimSpace(r.Class))
	inst := strings.ToLower(r.Instance)
	isUSB := strings.HasPrefix(inst, `usb\`)
	isBTDev := strings.HasPrefix(inst, `bthenum\dev_`) || strings.HasPrefix(inst, `bthle\dev_`)
	isBT := strings.HasPrefix(inst, `bth`) || strings.Contains(inst, `{00001124`)
	isHID := strings.HasPrefix(inst, `hid\vid_`) || strings.HasPrefix(inst, `hid\{0000`)
	external := isUSB || isBT || isHID
	lname := strings.ToLower(name)
	d := func(kind string) (Device, bool) { return Device{Name: name, Kind: kind, Battery: -1}, true }

	switch cls {
	case "media", "audioendpoint":
		if isUSB { // a USB headset or sound card
			return d("audio")
		}
	case "mouse":
		if external {
			return d("mouse")
		}
	case "keyboard":
		if external {
			return d("keyboard")
		}
	case "usb":
		if isUSB {
			return d("usb")
		}
	case "bluetooth":
		if isBTDev {
			return d("bt")
		}
	case "wpd", "portabledevices":
		if strings.Contains(inst, "usb") {
			return d("phone")
		}
	case "diskdrive":
		if strings.HasPrefix(inst, `usbstor\`) || isUSB {
			return d("usb")
		}
	case "ports", "modem", "net", "smartcardreader", "printer", "printqueue", "image":
		if isUSB {
			return d("usb")
		}
	case "hidclass":
		if !external {
			return Device{}, false
		}
		switch {
		case strings.Contains(lname, "mouse"), strings.Contains(lname, "ماوس"):
			return d("mouse")
		case strings.Contains(lname, "keyboard"), strings.Contains(lname, "كيبورد"):
			return d("keyboard")
		case strings.Contains(lname, "headset"), strings.Contains(lname, "headphone"), strings.Contains(lname, "سماع"):
			return d("audio")
		case strings.Contains(lname, "controller"), strings.Contains(lname, "gamepad"), strings.Contains(lname, "joystick"), strings.Contains(lname, "receiver"):
			if isBT {
				return d("bt")
			}
			return d("usb")
		}
	}
	return Device{}, false
}

// buildDeviceList filters, de-duplicates, merges battery readings and orders the devices.
func buildDeviceList(raw []rawDevice, limit int) []Device {
	seen := map[string]bool{}
	out := []Device{}
	for _, r := range raw {
		d, ok := classifyDevice(r)
		if !ok {
			continue
		}
		key := strings.ToLower(d.Kind + "|" + d.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	// Second pass: a Bluetooth headset often appears only as a profile node ("... Hands-Free AG"),
	// which is exactly the node that carries the battery. Merge those readings into the device
	// they belong to, or list the device on its own when nothing else matched.
	for _, r := range raw {
		if r.Battery < 0 || !isBluetoothInstance(r.Instance) {
			continue
		}
		name := cleanDeviceName(r.Name)
		if name == "" {
			continue
		}
		merged := false
		for i := range out {
			if sameDevice(out[i].Name, name) {
				out[i].Battery = betterBattery(out[i].Battery, r.Battery)
				merged = true
				break
			}
		}
		if merged {
			continue
		}
		key := "bt|" + strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Device{Name: name, Kind: "bt", Battery: r.Battery})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if kindOrder[out[i].Kind] != kindOrder[out[j].Kind] {
			return kindOrder[out[i].Kind] < kindOrder[out[j].Kind]
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// ---- device batteries ----

// isBluetoothInstance reports whether a device instance id belongs to the Bluetooth stack.
func isBluetoothInstance(inst string) bool {
	l := strings.ToLower(inst)
	return strings.HasPrefix(l, `bth`) // BTH\, BTHENUM\, BTHLE\, BTHLEDevice\, BTHHFENUM\
}

// nameSuffixes are the profile words Windows adds to a Bluetooth device's nodes.
var nameSuffixes = []string{
	" hands-free ag audio", " hands-free ag", " hands-free", " handsfree",
	" avrcp transport", " a2dp", " hfp", " rfcomm", " (rfcomm)",
	" bluetooth le device", " stereo", " audio",
}

// cleanDeviceName turns "Galaxy Buds2 Pro Hands-Free AG Audio" into "Galaxy Buds2 Pro".
func cleanDeviceName(s string) string {
	n := strings.TrimSpace(s)
	if low := strings.ToLower(n); strings.HasPrefix(low, "bluetooth le device (") && strings.HasSuffix(n, ")") {
		n = strings.TrimSpace(n[len("bluetooth le device (") : len(n)-1])
	}
	for changed := true; changed; {
		changed = false
		low := strings.ToLower(n)
		for _, suf := range nameSuffixes {
			if strings.HasSuffix(low, suf) && len(n) > len(suf) {
				n = strings.TrimSpace(n[:len(n)-len(suf)])
				changed = true
				break
			}
		}
	}
	return strings.TrimSpace(n)
}

// betterBattery keeps the finer reading: Windows sometimes reports 10% steps over the
// hands-free profile and 1% steps over Bluetooth LE for the same earbuds.
func betterBattery(old, fresh int) int {
	if fresh < 0 {
		return old
	}
	if old < 0 {
		return fresh
	}
	if fresh%10 != 0 && old%10 == 0 {
		return fresh
	}
	return old
}

// sameDevice matches a profile node name against an already listed device.
func sameDevice(listed, candidate string) bool {
	a, b := strings.ToLower(listed), strings.ToLower(candidate)
	if a == b {
		return true
	}
	long, short := a, b
	if len(a) < len(b) {
		long, short = b, a
	}
	if len(short) < 4 || !strings.HasPrefix(long, short) {
		return false
	}
	rest := long[len(short):]
	return rest[0] == ' ' || rest[0] == '('
}

// batteryFromProp reads the numeric DEVPROP value Windows stores for a Bluetooth battery.
// The type codes are the ones in the Windows SDK (devpropdef.h): SBYTE 0x02, BYTE 0x03,
// INT16 0x04, UINT16 0x05, INT32 0x06, UINT32 0x07, UINT64 0x09. The hands-free battery
// is a BYTE. (Versions up to 2.1.4 compared against 0x11, which is BOOLEAN, so a real
// reading was always thrown away.)
func batteryFromProp(propType uint32, b []byte) int {
	var v int64 = -1
	switch propType {
	case 0x02, 0x03: // SBYTE, BYTE
		if len(b) >= 1 {
			v = int64(b[0])
			if propType == 0x02 {
				v = int64(int8(b[0]))
			}
		}
	case 0x04: // INT16
		if len(b) >= 2 {
			v = int64(int16(binary.LittleEndian.Uint16(b)))
		}
	case 0x05: // UINT16
		if len(b) >= 2 {
			v = int64(binary.LittleEndian.Uint16(b))
		}
	case 0x06: // INT32
		if len(b) >= 4 {
			v = int64(int32(binary.LittleEndian.Uint32(b)))
		}
	case 0x07: // UINT32
		if len(b) >= 4 {
			v = int64(binary.LittleEndian.Uint32(b))
		}
	case 0x09: // UINT64
		if len(b) >= 8 {
			v = int64(binary.LittleEndian.Uint64(b))
		}
	}
	if v < 0 || v > 100 {
		return -1
	}
	return int(v)
}

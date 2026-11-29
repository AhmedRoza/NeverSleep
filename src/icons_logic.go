package main

// Tray / window icon choices. Letters match the options Ahmed picked from: a sun, b bolt, c cup,
// d power, e no-Zz, f bulb.
const DefaultIcon = "a"

func ValidIcon(s string) bool { return len(s) == 1 && s[0] >= 'a' && s[0] <= 'f' }

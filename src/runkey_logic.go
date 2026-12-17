package main

// runCommand is what the start-with-Windows value holds: this exe, started in the background
// at login. It lives here, without a build tag, so the exact string can be tested anywhere.
func runCommand(self string) string { return `"` + self + `" --background --boot` }

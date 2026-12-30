package main

import "C"

// WindowrecBridgeVersion is the first Go-side export consumed by the native
// N-API addon; the ABI grows here as Go logic replaces Rust addon paths.
//
//export WindowrecBridgeVersion
func WindowrecBridgeVersion() C.int {
	return 1
}

func main() {}

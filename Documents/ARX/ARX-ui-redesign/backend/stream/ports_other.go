//go:build !windows

package stream

import "go.bug.st/serial"

// ListPorts returns the serial ports worth probing. See ports_windows.go for
// why Windows is different.
func ListPorts() ([]string, error) {
	return serial.GetPortsList()
}

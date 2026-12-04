package stream

import "go.bug.st/serial/enumerator"

// ListPorts returns the serial ports worth probing.
//
// Windows lists every COM port, Bluetooth ones included, and opening or
// writing to a Bluetooth serial port can block for as long as Windows spends
// trying to reach the paired device -- indefinitely, on the Windows bench
// (2026-10-05): the backend never got past the startup search and never
// served the page. Mission control is a USB device, so only USB ports are
// listed.
func ListPorts() ([]string, error) {
	details, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, err
	}

	ports := []string{}
	for _, d := range details {
		if d.IsUSB {
			ports = append(ports, d.Name)
		}
	}

	return ports, nil
}

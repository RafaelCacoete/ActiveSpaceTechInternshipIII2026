package command

type UpdateSerialPortCommand struct {
	LocalCommand
	SerialPort string `json:"serial_port"`
}

func (c *UpdateSerialPortCommand) ToString() string {
	return "Update Serial Port to " + c.SerialPort
}

type LocalLogCommand struct {
	LocalCommand
	Command LogAction `json:"command"`
}

func (c *LocalLogCommand) ToString() string {
	if c.Command == LogStart {
		return "Start Local Log"
	}

	return "Stop Local Log"
}

// IgnitionPollCommand turns the ignition polls on or off. Never from the
// wire: the hub sends it when the page holding control arrives on the launch
// page or leaves it (or lets control go). Ignition is only watched from there,
// and every poll is air time cortex does not get.
type IgnitionPollCommand struct {
	LocalCommand
	Enabled bool
}

func (c *IgnitionPollCommand) ToString() string {
	if c.Enabled {
		return "Start Ignition Polls"
	}

	return "Stop Ignition Polls"
}

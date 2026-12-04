package command

// ReplayAction drives one page's own playhead.
//
// Analysis is per page, not per backend: the hub gives each connection its own
// player and parser, so one person can walk a recording while another runs the
// fill. These are not ICommands and are not in the registry -- they never
// reach mission control or the serial port.
type ReplayAction int

const (
	ReplayPlay ReplayAction = iota
	ReplayPause
	ReplaySeek
	ReplaySpeed
	ReplayClose
)

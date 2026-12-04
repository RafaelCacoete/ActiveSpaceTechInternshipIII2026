package hub

import (
	"crypto/subtle"
	"log"
	"os"
)

// Control is the gate between watching and commanding.
//
// Everyone who opens the page watches, and anyone may replay a recording --
// that is private to their own session. Sending anything to the rocket needs
// the password first, and only ONE page may hold control at a time.
//
// What this is: a guard against the wrong window being in focus, a visitor
// leaning on a keyboard, a second operator forgetting they are on the live
// link. What it is NOT: security. The socket is plain ws on a LAN or a
// Tailscale network, so anyone who can reach the port and read one packet has
// the password. Treat the network as the real boundary and this as the
// interlock inside it.
type Control struct {
	password string
}

// The environment variable that sets it, and the team's password when it is
// unset. A per-run random one was worse on a pad: the operator had to find the
// terminal the backend was started from before they could touch a valve.
const (
	PasswordEnv     = "ARX_CONTROL_PASSWORD"
	DefaultPassword = "rocket2627"
)

func NewControl() *Control {
	if p := os.Getenv(PasswordEnv); p != "" {
		log.Printf("Control password taken from %s", PasswordEnv)
		return &Control{password: p}
	}

	log.Printf("Control password is the built-in default (set %s to change it)", PasswordEnv)

	return &Control{password: DefaultPassword}
}

// Allows reports whether an attempt matches. Constant time, so the password
// cannot be guessed a character at a time off the reply latency.
func (c *Control) Allows(attempt string) bool {
	return subtle.ConstantTimeCompare([]byte(attempt), []byte(c.password)) == 1
}

// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "golang.org/x/sys/unix"

// The termios ioctls of term_unix.go.
const (
	tcgets = unix.TIOCGETA
	tcsets = unix.TIOCSETA
)

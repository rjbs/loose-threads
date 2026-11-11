package tui

import (
	"io"
	"os"
	"os/exec"
	"strings"

	xansi "github.com/charmbracelet/x/ansi"
)

// clipboardCommands are programs that set the system clipboard from
// their standard input, tried in order.
var clipboardCommands = [][]string{
	{"pbcopy"},
	{"wl-copy"},
	{"xclip", "-selection", "clipboard"},
}

// copyToClipboard puts s on the clipboard.  Locally, the first clipboard
// program that is installed and succeeds does it.  Over ssh those would
// set the remote machine's clipboard, which is not the one the person at
// the keyboard can paste from, so the terminal is asked to do it with
// OSC 52 instead.  That is also the fallback when no program works.  Under
// tmux, OSC 52 reaches the terminal only with "set-clipboard on".
func copyToClipboard(s string) error {
	if os.Getenv("SSH_TTY") == "" {
		for _, argv := range clipboardCommands {
			path, err := exec.LookPath(argv[0])
			if err != nil {
				continue
			}
			cmd := exec.Command(path, argv[1:]...)
			cmd.Stdin = strings.NewReader(s)
			if cmd.Run() == nil {
				return nil
			}
		}
	}
	_, err := io.WriteString(os.Stdout, xansi.SetSystemClipboard(s))
	return err
}

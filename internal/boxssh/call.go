package boxssh

import (
	"strings"

	"golang.org/x/crypto/ssh"
)

const sftpSubsystem = "sftp"

// sessionOptions win over the operator's settings: nothing asks, forwards, outlives the session or obeys its input.
var sessionOptions = []string{
	"-oBatchMode=yes",
	"-oStrictHostKeyChecking=yes",
	"-oUpdateHostKeys=no",
	"-oControlPath=none",
	"-oClearAllForwardings=yes",
	"-oForwardAgent=no",
	"-oForwardX11=no",
	"-k",
	"-oPermitLocalCommand=no",
	"-oRemoteCommand=none",
	"-oEscapeChar=none",
}

// call is what a box's ssh asks one session for; with neither a command nor sftp it is a shell.
type call struct {
	command  string
	sftp     bool
	terminal string // The value of TERM; empty without a terminal.
	hasTTY   bool
}

// take reports whether the request is accepted and, second, whether it starts the session.
func (c *call) take(request *ssh.Request) (bool, bool) {
	switch request.Type {
	case "pty-req":
		var terminal struct {
			Name string
			Rest []byte `ssh:"rest"`
		}

		if ssh.Unmarshal(request.Payload, &terminal) != nil {
			return false, false
		}

		c.terminal = terminal.Name
		c.hasTTY = true

		return true, false
	case "shell":
		return true, true
	case "exec":
		var wanted struct{ Command string }

		// ssh could read such a command as an option of its own and run a program on this machine.
		if ssh.Unmarshal(request.Payload, &wanted) != nil || strings.HasPrefix(wanted.Command, "-") {
			return false, false
		}

		c.command = wanted.Command

		return true, true
	case "subsystem":
		var wanted struct{ Name string }

		if ssh.Unmarshal(request.Payload, &wanted) != nil || wanted.Name != sftpSubsystem {
			return false, false
		}

		c.sftp = true

		return true, true
	}

	return false, false
}

// arguments keeps what a box chose behind "--", in one argument that take never lets begin with "-".
func (c *call) arguments(name string, target account) []string {
	arguments := make([]string, 0, len(sessionOptions)+9)
	arguments = append(arguments, sessionOptions...)
	// Command-line values keep the admitted login fixed across SSH config edits.
	arguments = append(arguments, "-l", target.user, "-p", target.port)

	if c.hasTTY {
		arguments = append(arguments, "-tt")
	} else {
		arguments = append(arguments, "-T")
	}

	switch {
	case c.sftp:
		return append(arguments, "-s", "--", name, sftpSubsystem)
	case c.command != "":
		return append(arguments, "--", name, c.command)
	default:
		return append(arguments, "--", name)
	}
}

package daemon

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// Reaped servers are visible before their watchers log exit; observer errors stay observable as -1.
func (f *fakeMCPServer) exitedNoFail() int {
	data, err := os.ReadFile(f.log + ".pids")
	if err != nil {
		return -1
	}

	exited := 0
	for value := range strings.FieldsSeq(string(data)) {
		pid, err := strconv.Atoi(value)
		if err != nil || pid <= 0 {
			return -1
		}

		err = syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			exited++
			continue
		}
		if err != nil {
			return -1
		}
	}

	return exited
}

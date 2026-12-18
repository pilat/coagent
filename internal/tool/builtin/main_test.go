package builtin

import (
	"fmt"
	"os"
	"testing"

	"github.com/pilat/coagent/internal/processsupervisor"
)

func TestMain(m *testing.M) {
	if handled, err := processsupervisor.RunGuardian(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		os.Exit(0)
	}

	os.Exit(m.Run())
}

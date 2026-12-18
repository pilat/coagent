package processsupervisor

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == guardianMode {
		if os.Getenv("COAGENT_TEST_GUARDIAN_EXEC_FAILURE") == "1" {
			os.Exit(1)
		}
		_, err := RunGuardian(os.Args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestProcessGuardianHelper(t *testing.T) {
	if os.Getenv("COAGENT_TEST_PROCESS_GUARDIAN") != "1" {
		return
	}

	separator := -1
	for i, arg := range os.Args {
		if arg == "--" {
			separator = i
			break
		}
	}
	if separator < 0 {
		fmt.Fprintln(os.Stderr, "guardian helper separator is missing")
		os.Exit(1)
	}

	_, err := RunGuardian(os.Args[separator+1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

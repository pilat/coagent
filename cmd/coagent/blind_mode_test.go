//go:build integration && linux && amd64

package main

import (
	"fmt"
	"os"
)

func runBlindMode() (bool, int) {
	if len(os.Args) < 2 {
		return false, 0
	}
	var err error
	switch os.Args[1] {
	case "__blind_launch":
		err = launchBlind(os.Args[2:])
	case "__blind_server":
		paths := blindControlPaths{project: os.Args[2], link: os.Args[3], nestedLink: os.Args[4]}
		err = blindControlServer(paths, os.Args[5] == "boxed")
	case agentArgument:
		if os.Getenv("BLINDFOLD_CONTROL_PROJECT") == "" {
			return false, 0
		}
		err = blindControlAgent()
	default:
		return false, 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return true, 1
	}
	return true, 0
}

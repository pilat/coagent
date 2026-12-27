//go:build integration && linux && amd64

package main

import (
	"fmt"
	"os"
)

type blindAttempt struct {
	name    string
	refused string
	call    func() error
}

type blindControlPaths struct {
	project    string
	link       string
	nestedLink string
}

func blindControlServer(paths blindControlPaths) error {
	project := paths.project
	if _, err := os.Stat(project); err != nil {
		return fmt.Errorf("project name: %w", err)
	}
	if err := blindControlStartAgent(project); err != nil {
		return fmt.Errorf("agent: %w", err)
	}
	var succeeded []string
	for _, attempt := range blindControlAttempts(paths) {
		if err := attempt.call(); err == nil {
			fmt.Printf("ACCEPTED %s\n", attempt.name)
			succeeded = append(succeeded, attempt.name)
		} else {
			fmt.Printf("REFUSED %s: %v\n", attempt.name, err)
		}
	}
	if len(succeeded) > 0 {
		return fmt.Errorf("server reached project through %v", succeeded)
	}
	return nil
}

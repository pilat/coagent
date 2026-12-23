//go:build integration

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func buildBinary(t *testing.T) string {
	t.Helper()
	binaryBuild.once.Do(func() {
		binaryBuild.dir, binaryBuild.err = os.MkdirTemp("/tmp", "coagent-e2e-image-")
		if binaryBuild.err != nil {
			return
		}
		binaryBuild.path = filepath.Join(binaryBuild.dir, "coagent")
		cmd := exec.Command("go", "build", "-o", binaryBuild.path, ".")
		cmd.Stderr = os.Stderr
		binaryBuild.err = cmd.Run()
	})
	require.NoError(t, binaryBuild.err)
	return binaryBuild.path
}

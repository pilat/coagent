//go:build integration && linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

func TestHarnessE2E_AMissingProjectFolderBelowADenyRuleIsNamed(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap not installed")
	}

	for _, moved := range []bool{false, true} {
		name := "removed"

		if moved {
			name = "moved away"
		}

		t.Run(name, func(t *testing.T) {
			f := newProcessFixture(t, true)
			f.start(t)

			// The deny rule masks the parent, so the host cannot detach the project's mount from the agent's box.
			project := filepath.Join(f.home, coagenthome.DirName, "projects", "demo")
			f.provider.set(func(request processModelRequest) processModelReply {
				marker := strings.TrimPrefix(request.marker(), "e2e:")
				callID := "write-" + marker

				if _, ok := request.result(callID); !ok {
					return processCall(callID, "write", map[string]any{
						"file_path": filepath.Join(project, marker+".txt"),
						"content":   marker,
					})
				}

				return processModelReply{Text: marker + "-complete"}
			})
			id := f.root(t, project)
			f.send(t, id, "e2e:first")
			f.await(t, id, "first-complete")
			f.idle(t, id)
			away := filepath.Join(f.base, "away")

			if moved {
				require.NoError(t, os.Rename(project, away))
			} else {
				require.NoError(t, os.RemoveAll(project))
			}

			f.send(t, id, "e2e:missing")
			f.await(t, id, fmt.Sprintf("resolve project root: directory %q does not exist", project))

			if moved {
				assert.NoFileExists(t, filepath.Join(away, "missing.txt"))
				require.NoError(t, os.Rename(away, project))
			} else {
				require.NoError(t, os.Mkdir(project, 0o700))
			}

			f.send(t, id, "e2e:back")
			f.await(t, id, "back-complete")
			assert.FileExists(t, filepath.Join(project, "back.txt"))
		})
	}
}

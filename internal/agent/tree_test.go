package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAgent_RefusesToRunWithoutItsTree(t *testing.T) {
	for _, name := range []string{"missing", "malformed", "empty directory", "missing sandbox", "disabled"} {
		t.Run(name, func(t *testing.T) {
			server, build := newScriptedServer(t)
			first := <-server.controls
			var tree sessionwire.Tree
			require.NoError(t, json.Unmarshal(first.GetTree(), &tree))
			switch name {
			case "malformed":
				payload := struct {
					WorkDir string              `json:"work_dir"`
					Sandbox sessionwire.Sandbox `json:"sandbox"`
					Models  string              `json:"models"`
				}{
					WorkDir: tree.WorkDir,
					Sandbox: sessionwire.Sandbox{
						Enabled: false,
					},
					Models: "x",
				}
				data, err := json.Marshal(payload)
				require.NoError(t, err)
				server.controls <- &agentv1.AttachResponse{Message: &agentv1.AttachResponse_Tree{
					Tree: data,
				}}
			case "empty directory":
				tree.WorkDir = ""
				server.controls <- treeMessage(t, tree)
			case "missing sandbox":
				tree.Sandbox = nil
				server.controls <- treeMessage(t, tree)
			case "disabled":
				server.controls <- first
			}
			calls := make(chan struct{}, 1)
			server.onChat = func(context.Context, llmwire.Request) (*llmwire.Response, error) {
				calls <- struct{}{}
				return nil, context.Canceled
			}
			cancel, done := startAgent(t, New(server, build))
			server.controls <- activateMessage(1)
			end := receive(t, server.ends)
			assert.False(t, end.report.Panicked)
			if name == "disabled" {
				assert.Empty(t, end.report.OpenError)
				assert.Len(t, calls, 1)
			} else {
				assert.Equal(t,
					sessionwire.AssemblyErrorText("session record, workdir and store are required"),
					end.report.OpenError,
				)
				assert.Empty(t, calls)
			}
			cancel()
			receive(t, done)
		})
	}
}

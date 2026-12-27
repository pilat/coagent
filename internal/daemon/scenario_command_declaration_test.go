package daemon

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestHarnessScenario_OnlyDeclaredCommandsHoldLaterInput(t *testing.T) {
	for _, tools := range []string{"read", "read, set_budget"} {
		t.Run(tools, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once

			h := newHarness(t, harnessOptions{
				configure: func(cfg *config.Config) {
					dir := filepath.Join(cfg.WorkDir, ".coagent", "agents")
					require.NoError(t, os.MkdirAll(dir, 0o755))
					body := "---\nname: build\ndescription: Read project files\ntools: [" + tools + "]\n---\nRead the project.\n"
					require.NoError(t, os.WriteFile(filepath.Join(dir, "build.md"), []byte(body), 0o600))
				},
				respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
					if hasToolResultFor(messages, "read") {
						if hasUserContaining(messages, "later input") {
							return textReply("later accepted")
						}

						return textReply("later held")
					}

					once.Do(func() { close(entered) })
					<-release

					return callReply("read-agent", "read", `{"file_path":".coagent/agents/build.md"}`)
				},
			})
			defer closeOnce(release)
			root := h.send("/budget consider a checkpoint", nil)
			requireBarrierSignal(t, entered, "command did not reach the model")
			h.say(root, "later input")
			closeOnce(release)
			h.waitAnswer(root, "later accepted")
			h.requireInboxDrained(root)
			wantHeld := 0
			if tools != "read" {
				wantHeld = 1
			}

			assert.Equal(t, wantHeld, h.countOutbox(root, func(content string) bool { return content == "later held" }))
			assert.Equal(
				t,
				wantHeld,
				h.countOutbox(root, func(content string) bool { return content == "/budget was not changed" }),
			)
		})
	}
}

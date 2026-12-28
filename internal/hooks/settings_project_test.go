package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestLoadFollowsProjectSymlinkOnlyInsideProject(t *testing.T) {
	for _, tt := range []struct {
		name     string
		outside  bool
		relative bool
		folder   bool
	}{
		{name: "absolute link inside"},
		{name: "relative link inside", relative: true},
		{name: "linked folder inside", folder: true},
		{name: "absolute link outside", outside: true},
		{name: "relative link outside", outside: true, relative: true},
		{name: "linked folder outside", outside: true, folder: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newHookFixture(t)
			f.settings(t, "global", hookSettings("PreToolUse", "*", commandHandler("exit 2")))
			target := filepath.Join(f.dir, "shared", "settings.json")
			if tt.outside {
				target = filepath.Join(t.TempDir(), "settings.json")
			}
			settings, err := json.Marshal(hookSettings("PreToolUse", "*", commandHandler("printf linked >&2; exit 2")))
			require.NoError(t, err)
			writeHookFile(t, target, settings)
			link := filepath.Join(f.dir, ".claude", "settings.json")
			if tt.folder {
				link = filepath.Dir(link)
				target = filepath.Dir(target)
			}
			require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
			if tt.relative {
				target, err = filepath.Rel(filepath.Dir(link), target)
				require.NoError(t, err)
			}
			require.NoError(t, os.Symlink(target, link))
			hooks := f.load(t)
			require.NotNil(t, hooks)
			refusal := hooks.BeforeCall(f.ctx, bashCall()).Refusal
			assert.Contains(t, refusal, "hook error:")
			assert.Equal(t, !tt.outside, strings.Contains(refusal, "linked"))
		})
	}
}

func TestLoadIgnoresAPipeWithoutHanging(t *testing.T) {
	f := newHookFixture(t)
	f.settings(t, "settings.local.json", hookSettings("PreToolUse", "*", commandHandler("exit 2")))
	path := filepath.Join(f.dir, ".claude", "settings.json")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	loaded := make(chan *Hooks, 1)
	go func() {
		hooks, err := Load(f.ctx, f.dir, 42, sessionwire.SourceFile{}, f.launch)
		assert.NoError(t, err)
		loaded <- hooks
	}()
	select {
	case hooks := <-loaded:
		assert.NotNil(t, hooks)
		entries := f.logs.FilterMessage("hooks_settings_invalid").All()
		require.Len(t, entries, 1)
		assert.Equal(t, path, entries[0].ContextMap()["path"])
	case <-time.After(5 * time.Second):
		t.Fatal("hung on a pipe without a writer")
	}
}

func TestLoadReportsALinkWithoutATarget(t *testing.T) {
	for _, folder := range []bool{false, true} {
		t.Run(fmt.Sprint("folder=", folder), func(t *testing.T) {
			f := newHookFixture(t)
			f.settings(t, "global", hookSettings("PreToolUse", "*", commandHandler("exit 2")))
			link := filepath.Join(f.dir, ".claude", "settings.json")
			if folder {
				link = filepath.Dir(link)
			}
			require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
			require.NoError(t, os.Symlink(filepath.Join(t.TempDir(), "missing"), link))
			assert.NotNil(t, f.load(t))
			entries := f.logs.FilterMessage("hooks_settings_invalid").All()
			require.NotEmpty(t, entries)
			for _, entry := range entries {
				assert.Equal(t, zap.WarnLevel, entry.Level)
				assert.Contains(t, entry.ContextMap()["error"], "link has no target")
			}
		})
	}
}

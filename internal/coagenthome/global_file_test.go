package coagenthome

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadGlobalContext_FollowsOnlyTheOperatorsLink(t *testing.T) {
	for _, test := range []struct {
		name    string
		winner  string
		refused bool
	}{
		{name: "linked claude folder", winner: ".claude/CLAUDE.md"},
		{name: "linked config folder", winner: ".config/opencode/AGENTS.md"},
		{name: "linked coagent home", winner: ".coagent/AGENTS.md"},
		{name: "global context linked to regular claude file", winner: ".coagent/AGENTS.md"},
		{name: "linked fallback file", winner: ".codex/AGENTS.md", refused: true},
		{name: "linked opencode folder", winner: ".gemini/GEMINI.md", refused: true},
		{name: "linked fallback folder with linked document", winner: ".codex/AGENTS.md", refused: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			target := filepath.Join(t.TempDir(), "dotfiles")
			require.NoError(t, os.Mkdir(target, 0o700))
			outside := filepath.Join(t.TempDir(), "outside.md")
			writeHomeSource(t, outside, "outside instructions")
			switch test.name {
			case "linked claude folder":
				writeHomeSource(t, filepath.Join(target, "CLAUDE.md"), "chosen instructions")
				require.NoError(t, os.Symlink(target, filepath.Join(home, ".claude")))
			case "linked config folder":
				writeHomeSource(t, filepath.Join(target, "opencode", "AGENTS.md"), "chosen instructions")
				require.NoError(t, os.Symlink(target, filepath.Join(home, ".config")))
			case "linked coagent home":
				writeHomeSource(t, filepath.Join(target, "AGENTS.md"), "chosen instructions")
				require.NoError(t, os.Symlink(target, filepath.Join(home, DirName)))
			case "global context linked to regular claude file":
				claude := filepath.Join(home, ".claude", "CLAUDE.md")
				writeHomeSource(t, claude, "chosen instructions")
				require.NoError(t, os.Mkdir(filepath.Join(home, DirName), 0o700))
				require.NoError(t, os.Symlink(claude, filepath.Join(home, DirName, "AGENTS.md")))
			case "linked fallback file":
				require.NoError(t, os.Mkdir(filepath.Join(home, ".claude"), 0o700))
				require.NoError(t, os.Symlink(outside, filepath.Join(home, ".claude", "CLAUDE.md")))
			case "linked opencode folder":
				writeHomeSource(t, filepath.Join(target, "AGENTS.md"), "outside instructions")
				require.NoError(t, os.Mkdir(filepath.Join(home, ".config"), 0o700))
				require.NoError(t, os.Symlink(target, filepath.Join(home, ".config", "opencode")))
			case "linked fallback folder with linked document":
				require.NoError(t, os.Symlink(target, filepath.Join(home, ".claude")))
				require.NoError(t, os.Symlink(outside, filepath.Join(target, "CLAUDE.md")))
			}
			winner := filepath.Join(home, filepath.FromSlash(test.winner))
			if test.refused {
				writeHomeSource(t, winner, "chosen instructions")
			}
			path, content, err := ReadGlobalContext()
			if test.refused {
				require.ErrorIs(t, err, syscall.ELOOP)
				require.ErrorContains(t, err, "leads through a link that is not followed")
				require.ErrorContains(t, err, "link the real file to ~/.coagent/AGENTS.md instead")
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, winner, path)
			assert.Equal(t, []byte("chosen instructions"), content)
			assert.NotContains(t, string(content), "outside")
		})
	}
}

func TestGlobalFiles_RefuseWhatIsNotASmallRegularFile(t *testing.T) {
	for _, source := range []string{"context", "skill"} {
		for _, shape := range []string{"pipe", "oversized"} {
			t.Run(source+"/"+shape, func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				path := filepath.Join(home, DirName, "AGENTS.md")
				if source == "skill" {
					path = filepath.Join(home, DirName, skillsDirName, "walk.md")
				}
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
				if shape == "pipe" {
					require.NoError(t, syscall.Mkfifo(path, 0o600))
				} else {
					require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", 2<<20+1)), 0o600))
				}
				type result struct {
					content []byte
					err     error
				}
				done := make(chan result, 1)
				go func() {
					if source == "context" {
						_, content, err := ReadGlobalContext()
						done <- result{content: content, err: err}

						return
					}
					files, _, err := GlobalSkills()
					if err != nil {
						done <- result{err: err}

						return
					}
					content, err := fs.ReadFile(files, "walk.md")
					done <- result{content: content, err: err}
				}()
				select {
				case got := <-done:
					require.Error(t, got.err)
					assert.Empty(t, got.content)
					if shape == "pipe" {
						require.ErrorContains(t, got.err, "not a regular file")
					} else {
						require.ErrorContains(t, got.err, "larger than 2 MB")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("reading a global input blocked")
				}
			})
		}
	}
}

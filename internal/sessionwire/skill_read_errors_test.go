package sessionwire

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type refusingSkillFS struct {
	fs.FS
	name string
	err  error
}

func TestReadSkillFolders_SkipsUnreadableSupportingEntries(t *testing.T) {
	for _, shape := range []string{"file", "folder", "vanished", "root", "document"} {
		t.Run(shape, func(t *testing.T) {
			files := fstest.MapFS{
				SkillFileName: &fstest.MapFile{Data: []byte("document")},
				"good":        &fstest.MapFile{Data: []byte("good")},
				"blocked":     &fstest.MapFile{Data: []byte("unreadable")},
			}
			name, cause := "blocked", fs.ErrPermission
			if shape == "folder" {
				files["blocked"].Mode = fs.ModeDir
				files["blocked/child"] = &fstest.MapFile{Data: []byte("private")}
			}
			if shape == "vanished" {
				cause = fs.ErrNotExist
			}
			if shape == "root" {
				name = "."
			}
			if shape == "document" {
				name = SkillFileName
			}
			got, err := ReadSkillFolders([]SourceFile{{Name: "walk", Path: "walk/SKILL.md", folder: true}},
				func(string) (*testSkillFolder, error) {
					return &testSkillFolder{files: refusingSkillFS{FS: files, name: name, err: cause}}, nil
				})
			if shape == "root" || shape == "document" {
				require.Error(t, err)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, []SkillFile{{Path: "good", Content: []byte("good")}}, got[0].Files)
			assert.Equal(t, []string{"blocked (cannot be read)"}, got[0].Skipped)
		})
	}
}

func (f refusingSkillFS) Open(name string) (fs.File, error) {
	if name == f.name {
		return nil, f.err
	}
	return f.FS.Open(name)
}

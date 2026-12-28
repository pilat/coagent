package sessionwire

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadSkillFiles(t *testing.T) {
	for _, test := range []struct {
		name    string
		files   fstest.MapFS
		want    []SourceFile
		missing bool
	}{
		{
			name: "folder skill",
			files: fstest.MapFS{
				"skills/guide/SKILL.md": &fstest.MapFile{Data: []byte("folder body")},
			},
			want: []SourceFile{{
				Name:    "guide",
				Path:    "skills/guide/SKILL.md",
				Content: []byte("folder body"),
				folder:  true,
			}},
		},
		{
			name: "file skill",
			files: fstest.MapFS{
				"skills/guide.md": &fstest.MapFile{Data: []byte("file body")},
			},
			want: []SourceFile{{
				Name:    "guide",
				Path:    "skills/guide.md",
				Content: []byte("file body"),
			}},
		},
		{
			name: "hidden source files and folders",
			files: fstest.MapFS{
				"skills/.hidden.md":        &fstest.MapFile{Data: []byte("hidden text")},
				"skills/.private/SKILL.md": &fstest.MapFile{Data: []byte("hidden folder text")},
			},
			want: []SourceFile{
				{Name: ".hidden", Path: "skills/.hidden.md", Content: []byte("hidden text")},
				{Name: ".private", Path: "skills/.private/SKILL.md", Content: []byte("hidden folder text"), folder: true},
			},
		},
		{
			name: "folder without document",
			files: fstest.MapFS{
				"skills/guide/support.txt": &fstest.MapFile{Data: []byte("support")},
			},
		},
		{
			name: "foreign ending",
			files: fstest.MapFS{
				"skills/guide.txt": &fstest.MapFile{Data: []byte("ignored")},
			},
		},
		{
			name:    "missing directory",
			files:   fstest.MapFS{},
			missing: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := ReadSkillFiles(test.files, "skills")
			if test.missing {
				require.ErrorIs(t, err, fs.ErrNotExist)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestReadSubagentFiles(t *testing.T) {
	for _, test := range []struct {
		name    string
		files   fstest.MapFS
		want    []SourceFile
		missing bool
	}{
		{
			name: "markdown file",
			files: fstest.MapFS{
				"agents/scout.md": &fstest.MapFile{Data: []byte("scout body")},
			},
			want: []SourceFile{{
				Name:    "scout",
				Path:    "agents/scout.md",
				Content: []byte("scout body"),
			}},
		},
		{
			name: "directory is not a definition",
			files: fstest.MapFS{
				"agents/scout.md/nested.md": &fstest.MapFile{Data: []byte("ignored")},
			},
		},
		{
			name: "foreign ending",
			files: fstest.MapFS{
				"agents/scout.txt": &fstest.MapFile{Data: []byte("ignored")},
			},
		},
		{
			name:    "missing directory",
			files:   fstest.MapFS{},
			missing: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := ReadSubagentFiles(test.files, "agents")
			if test.missing {
				require.ErrorIs(t, err, fs.ErrNotExist)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

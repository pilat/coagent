package sessionwire

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadSkillFolders_QuotesAndSkipsControlNames(t *testing.T) {
	files := fstest.MapFS{
		SkillFileName:       &fstest.MapFile{Data: []byte("document")},
		"bad\nfile":         &fstest.MapFile{Data: []byte("bad")},
		"tab\tfolder/child": &fstest.MapFile{Data: []byte("bad")},
		".hidden\r":         &fstest.MapFile{Data: []byte("bad")},
		"good":              &fstest.MapFile{Data: []byte("good")},
	}
	got, err := ReadSkillFolders([]SourceFile{{Path: "walk/SKILL.md", folder: true}},
		func(string) (*testSkillFolder, error) { return &testSkillFolder{files: files}, nil })
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, []SkillFile{{Path: "good", Content: []byte("good")}}, got[0].Files)
	for _, name := range []string{"bad\nfile", "tab\tfolder", ".hidden\r"} {
		assert.Contains(t, got[0].Skipped, fmt.Sprintf("%q (a control character)", name))
	}
	assert.NotContains(t, strings.Join(got[0].Skipped, ""), "\n")
	assert.NotContains(t, strings.Join(got[0].Skipped, ""), "\t")
	info, err := fs.Stat(files, "bad\nfile")
	require.NoError(t, err)
	reader := skillFolderReader{entries: maxSkillEntries}
	require.ErrorIs(t, reader.visit("bad\nfile", fs.FileInfoToDirEntry(info), nil), fs.SkipAll)
	assert.Equal(t, []string{`"bad\nfile" and what follows it (more than 500 entries)`}, reader.skipped)
}

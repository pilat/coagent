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

var skillReadCases = []struct {
	name    string
	files   fstest.MapFS
	want    []SkillFile
	skipped []string
}{
	{
		name: "nested files and authoritative document",
		files: fstest.MapFS{
			SkillFileName:         &fstest.MapFile{Data: []byte("opened document")},
			"references/guide.md": &fstest.MapFile{Data: []byte("guide")},
			"scripts/run.sh":      &fstest.MapFile{Data: []byte("run")},
		},
		want: []SkillFile{
			{Path: "references/guide.md", Content: []byte("guide")},
			{Path: "scripts/run.sh", Content: []byte("run")},
		},
	},
	{
		name: "hidden files and folders",
		files: fstest.MapFS{
			SkillFileName: &fstest.MapFile{Data: []byte("opened document")},
			".env":        &fstest.MapFile{Data: []byte("private words")},
			".git/data":   &fstest.MapFile{Data: []byte("private history")},
		},
		skipped: []string{".env (hidden)", ".git (hidden)"},
	},
	{
		name: "links and special files",
		files: fstest.MapFS{
			SkillFileName: &fstest.MapFile{Data: []byte("opened document")},
			"link":        &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("elsewhere")},
			"pipe":        &fstest.MapFile{Mode: fs.ModeNamedPipe},
			"socket":      &fstest.MapFile{Mode: fs.ModeSocket},
			"device":      &fstest.MapFile{Mode: fs.ModeDevice},
		},
		skipped: []string{
			"device (a link or not a regular file)", "link (a link or not a regular file)",
			"pipe (a link or not a regular file)", "socket (a link or not a regular file)",
		},
	},
	{
		name: "oversized file does not discard the next one",
		files: fstest.MapFS{
			SkillFileName: &fstest.MapFile{Data: []byte("opened document")},
			"large":       &fstest.MapFile{Data: make([]byte, maxSourceFileBytes+1)},
			"next":        &fstest.MapFile{Data: []byte("next")},
		},
		want:    []SkillFile{{Path: "next", Content: []byte("next")}},
		skipped: []string{"large (larger than 2 MB)"},
	},
}

type testSkillFolder struct {
	files  fs.FS
	closed bool
}

func TestReadSkillFolders(t *testing.T) {
	for _, test := range skillReadCases {
		t.Run(test.name, func(t *testing.T) {
			folder := &testSkillFolder{files: test.files}
			got, err := ReadSkillFolders([]SourceFile{{
				Name: "walk", Path: "skills/walk/SKILL.md",
				Content: []byte("stale document"), folder: true,
			}}, func(name string) (*testSkillFolder, error) {
				assert.Equal(t, "skills/walk", name)

				return folder, nil
			})
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, []byte("opened document"), got[0].Content)
			assert.Equal(t, test.want, got[0].Files)
			assert.Equal(t, test.skipped, got[0].Skipped)
			assert.True(t, folder.closed)
		})
	}
	t.Run("skill size stops the walk", checkSkillByteLimit)
	for _, directories := range []bool{false, true} {
		t.Run(fmt.Sprintf("entry limit directories=%t", directories), func(t *testing.T) {
			checkSkillEntryLimit(t, directories)
		})
	}
	for _, failure := range []string{"cannot open", "oversized document"} {
		t.Run(failure, func(t *testing.T) { checkSkillReadFailure(t, failure) })
	}
	t.Run("single file opens no folder", checkSingleFileSkill)
}

func TestLimitSkillFiles(t *testing.T) {
	files := []SkillFile{{Path: "data", Content: make([]byte, maxSkillBytes-1)}}
	skills := []SourceFile{
		{Name: "marketplace", Content: []byte("early text"), Files: files},
		{Name: "global", Content: []byte("later text"), Files: files},
	}
	sources := Sources{Skills: skills}
	LimitSources(&sources)
	skills = sources.Skills
	assert.Nil(t, skills[0].Files)
	assert.Equal(t, []byte("early text"), skills[0].Content)
	assert.Contains(t, strings.Join(skills[0].Skipped, " "), "more than 16 MB")
	assert.Equal(t, files, skills[1].Files)
	assert.Equal(t, []byte("later text"), skills[1].Content)
	assert.Empty(t, skills[1].Skipped)
}

func (f *testSkillFolder) FS() fs.FS {
	return f.files
}

func (f *testSkillFolder) Close() error {
	f.closed = true

	return nil
}

func checkSkillByteLimit(t *testing.T) {
	t.Helper()
	files := fstest.MapFS{SkillFileName: &fstest.MapFile{Data: []byte("document")}}
	for index := range 6 {
		files[fmt.Sprintf("file-%d", index)] = &fstest.MapFile{Data: make([]byte, maxSourceFileBytes)}
	}
	got, err := ReadSkillFolders([]SourceFile{{Name: "walk", Path: "walk/SKILL.md", folder: true}},
		func(string) (*testSkillFolder, error) { return &testSkillFolder{files: files}, nil })
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Len(t, got[0].Files, 3)
	assert.Equal(t, []string{"file-3 and what follows it (the skill holds more than 8 MB)"}, got[0].Skipped)
}

func checkSkillEntryLimit(t *testing.T, directories bool) {
	t.Helper()
	files := fstest.MapFS{SkillFileName: &fstest.MapFile{Data: []byte("document")}}
	for index := range maxSkillEntries + 2 {
		entry := &fstest.MapFile{Data: []byte("entry")}
		if directories {
			entry.Mode = fs.ModeDir
		}
		files[fmt.Sprintf("entry-%03d", index)] = entry
	}
	got, err := ReadSkillFolders([]SourceFile{{Name: "walk", Path: "walk/SKILL.md", folder: true}},
		func(string) (*testSkillFolder, error) { return &testSkillFolder{files: files}, nil })
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, []string{"entry-499 and what follows it (more than 500 entries)"}, got[0].Skipped)
	if directories {
		assert.Empty(t, got[0].Files)
	} else {
		assert.Len(t, got[0].Files, maxSkillEntries-1)
	}
}

func checkSkillReadFailure(t *testing.T, failure string) {
	t.Helper()
	good := SourceFile{Name: "plain", Path: "plain.md", Content: []byte("plain")}
	got, err := ReadSkillFolders([]SourceFile{
		{Name: "bad", Path: "bad/SKILL.md", folder: true}, good,
	}, func(string) (*testSkillFolder, error) {
		if failure == "cannot open" {
			return nil, fs.ErrPermission
		}

		return &testSkillFolder{files: fstest.MapFS{
			SkillFileName: &fstest.MapFile{Data: make([]byte, maxSourceFileBytes+1)},
		}}, nil
	})
	require.ErrorContains(t, err, "skill bad")
	assert.Equal(t, []SourceFile{good}, got)
}

func checkSingleFileSkill(t *testing.T) {
	t.Helper()
	want := []SourceFile{{Name: "plain", Path: "SKILL.md", Content: []byte("plain")}}
	got, err := ReadSkillFolders(want, func(string) (*testSkillFolder, error) {
		t.Fatal("a single-file skill has no folder")

		return nil, fs.ErrInvalid
	})
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

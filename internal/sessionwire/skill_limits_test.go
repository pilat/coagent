package sessionwire

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadSkillFolders_LimitsFilesBeforeReturning(t *testing.T) {
	files := fstest.MapFS{SkillFileName: &fstest.MapFile{Data: []byte("document")}}
	for index := range 3 {
		files[fmt.Sprintf("file-%d", index)] = &fstest.MapFile{Data: make([]byte, maxSourceFileBytes-100)}
	}
	var skills []SourceFile
	for index := range 4 {
		skills = append(skills, SourceFile{Path: fmt.Sprintf("skill-%d/SKILL.md", index), folder: true})
	}
	got, err := ReadSkillFolders(skills, func(string) (*testSkillFolder, error) {
		return &testSkillFolder{files: files}, nil
	})
	require.NoError(t, err)
	require.Len(t, got, 4)
	total := 0
	for index, skill := range got {
		if index < 2 {
			assert.Empty(t, skill.Files, "earlier skill %d must release its files", index)
		} else {
			assert.Len(t, skill.Files, 3, "later skill %d keeps its files", index)
		}
		for _, file := range skill.Files {
			total += len(file.Content)
		}
	}
	assert.LessOrEqual(t, total, maxSkillsBytes, "ReadSkillFolders must return a bounded bundle")
}

func TestLimitSkillFiles_CountsNames(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		t.Run(fmt.Sprintf("hidden=%t", hidden), func(t *testing.T) {
			var files []SkillFile
			var skipped []string
			prefix := strings.Repeat(strings.Repeat("d", 240)+"/", 12)
			for index := range 480 {
				name := fmt.Sprintf("%sentry-%03d-%s", prefix, index, strings.Repeat("n", 230))
				if hidden {
					skipped = append(skipped, name+" (hidden)")
				} else {
					files = append(files, SkillFile{Path: name})
				}
			}
			skills := make([]SourceFile, 12)
			for index := range skills {
				skills[index] = SourceFile{Name: fmt.Sprintf("skill-%d", index), Files: files, Skipped: skipped}
			}
			sources := Sources{Skills: skills}
			LimitSources(&sources)
			skills = sources.Skills
			encoded, err := json.Marshal(skills)
			require.NoError(t, err)
			assert.Less(t, len(encoded), 17<<20, "names and omission messages must consume the bundle budget")
			assert.Empty(t, skills[0].Files)
			assert.Len(t, skills[0].Skipped, 1)
			assert.Len(t, skills[11].Files, len(files))
			assert.Len(t, skills[11].Skipped, len(skipped))
		})
	}
}

func TestLimitSkillFiles_CountsEmptyFileOverhead(t *testing.T) {
	oneLetter := make([]SkillFile, 26)
	for index := range oneLetter {
		oneLetter[index] = SkillFile{Path: string(rune('a' + index)), Content: []byte{}}
	}
	twoLetters := make([]SkillFile, 500)
	for index := range twoLetters {
		twoLetters[index] = SkillFile{
			Path:    string([]byte{byte('a' + index/26), byte('a' + index%26)}),
			Content: []byte{},
		}
	}
	for _, test := range []struct {
		name   string
		files  []SkillFile
		skills int
	}{
		{name: "one-letter names", files: oneLetter, skills: 50000},
		{name: "two-letter names", files: twoLetters, skills: 3000},
	} {
		t.Run(test.name, func(t *testing.T) {
			skills := make([]SourceFile, test.skills)
			for index := range skills {
				skills[index] = SourceFile{Name: fmt.Sprintf("skill-%d", index), Files: test.files}
			}
			sources := Sources{Skills: skills}
			LimitSources(&sources)
			skills = sources.Skills
			encoded, err := json.Marshal(skills)
			require.NoError(t, err)
			assert.LessOrEqual(t, len(encoded), 32<<20, "empty-file JSON overhead must consume the bundle budget")
		})
	}
}

func TestLimitSkillFiles_LeavesTextOnlySkillsUnchanged(t *testing.T) {
	text := SourceFile{Name: "plain", Content: []byte("ordinary instructions")}
	skills := []SourceFile{
		text,
		{Files: []SkillFile{{Content: make([]byte, maxSkillsBytes-skillFileOverhead-3*sourceOverhead)}}},
	}
	sources := Sources{Skills: skills}
	LimitSources(&sources)
	skills = sources.Skills
	assert.Equal(t, text, skills[0], "a text-only skill must not gain a folder envelope")
	assert.Empty(t, skills[1].Files, "instruction text takes priority over supporting files")
}

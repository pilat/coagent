package builtin

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fileLedgerFixture map[string]ReadRecord

func TestWriteTool_ReadLedgerDistinguishesSiblingPaths(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	invalid := filepath.Join(dir, "file\xff")
	valid := filepath.Join(dir, "file\uFFFD")
	stamp := time.Unix(1, 0)
	for _, path := range []string{invalid, valid} {
		require.NoError(t, os.WriteFile(path, []byte("same"), 0o600))
		require.NoError(t, os.Chtimes(path, stamp, stamp))
	}

	ledger := make(fileLedgerFixture)
	writer := newWriteTool(dir, nil, ledger)
	require.NoError(t, writer.refreshRead(t.Context(), invalid))
	require.ErrorContains(t, writer.authorizeOverwrite(t.Context(), valid), "use read on the file first")
	require.NoError(t, writer.authorizeOverwrite(t.Context(), invalid))
	require.NoError(t, writer.refreshRead(t.Context(), valid))
	require.NoError(t, writer.authorizeOverwrite(t.Context(), valid))
	require.Len(t, ledger, 2)
}

func TestWriteTool_OverwritesOnlyWhatWasRead(t *testing.T) {
	t.Parallel()

	type step struct {
		op   string
		path string
	}
	for name, tt := range map[string]struct {
		before []step
		target string
		refuse string
	}{
		"unread":                         {target: "real.txt", refuse: "use read on the file first"},
		"unread through a link":          {target: "link.txt", refuse: "use read on the file first"},
		"read then changed":              {before: []step{{op: "read", path: "real.txt"}, {op: "change", path: "real.txt"}}, target: "real.txt", refuse: "changed since"},
		"link read then target changed":  {before: []step{{op: "read", path: "link.txt"}, {op: "change", path: "real.txt"}}, target: "link.txt", refuse: "changed since"},
		"read":                           {before: []step{{op: "read", path: "real.txt"}}, target: "real.txt"},
		"read through a link":            {before: []step{{op: "read", path: "link.txt"}}, target: "real.txt"},
		"written through a link":         {before: []step{{op: "read", path: "real.txt"}}, target: "link.txt"},
		"read through a linked folder":   {before: []step{{op: "read", path: "folder/real.txt"}}, target: "real.txt"},
		"touched but with the same text": {before: []step{{op: "read", path: "real.txt"}, {op: "touch", path: "real.txt"}}, target: "real.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			path := filepath.Join(dir, "real.txt")
			require.NoError(t, os.WriteFile(path, []byte("before"), 0o600))
			require.NoError(t, os.Symlink("real.txt", filepath.Join(dir, "link.txt")))
			require.NoError(t, os.Symlink(dir, filepath.Join(dir, "folder")))
			ledger := make(fileLedgerFixture)
			want := "before"
			for _, s := range tt.before {
				switch s.op {
				case "read":
					_, err := newReadTool(dir, ledger).Execute(t.Context(), mustJSON(t, readParams{FilePath: s.path}))
					require.NoError(t, err)
				case "change":
					want = "changed elsewhere"
					require.NoError(t, os.WriteFile(path, []byte(want), 0o600))
				case "touch":
					later := time.Now().Add(time.Hour)
					require.NoError(t, os.Chtimes(path, later, later))
				}
			}

			_, err = newWriteTool(dir, nil, ledger).
				Execute(t.Context(), mustJSON(t, writeParams{FilePath: tt.target, Content: "after"}))
			if tt.refuse == "" {
				require.NoError(t, err)
				want = "after"
				assert.Equal(t, []string{path}, slices.Collect(maps.Keys(ledger)), "one record per file")
			} else {
				require.ErrorContains(t, err, tt.refuse)
			}

			content, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, want, string(content))
		})
	}
}

func (l fileLedgerFixture) LookupRead(_ context.Context, path string) (ReadRecord, bool, error) {
	record, found := l[path]

	return record, found, nil
}

func (l fileLedgerFixture) RecordRead(_ context.Context, path string, record ReadRecord) error {
	l[path] = record

	return nil
}

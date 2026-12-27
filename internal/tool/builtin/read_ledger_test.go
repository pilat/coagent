package builtin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	writer := newWriteToolWithAccess(dir, nil, nil, directFileMutator{}, ledger)
	require.NoError(t, writer.refreshRead(t.Context(), invalid))
	require.ErrorContains(t, writer.authorizeOverwrite(t.Context(), valid), "use read on the file first")
	require.NoError(t, writer.authorizeOverwrite(t.Context(), invalid))
	require.NoError(t, writer.refreshRead(t.Context(), valid))
	require.NoError(t, writer.authorizeOverwrite(t.Context(), valid))
	require.Len(t, ledger, 2)
}

func (l fileLedgerFixture) LookupRead(_ context.Context, path string) (ReadRecord, bool, error) {
	record, found := l[path]

	return record, found, nil
}

func (l fileLedgerFixture) RecordRead(_ context.Context, path string, record ReadRecord) error {
	l[path] = record

	return nil
}

package builtin

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"

	"github.com/pilat/coagent/internal/safefile"
)

//nolint:wsl_v5 // Stat and full-byte hashing must describe one observed version.
func recordFingerprint(workDir, name string) (string, ReadRecord, error) {
	path := resolveTarget(workDir, name)

	file, info, err := safefile.OpenRegular(path)
	if err != nil {
		return "", ReadRecord{}, fmt.Errorf("open file for read ledger: %w", err)
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		return "", ReadRecord{}, fmt.Errorf("hash file for read ledger: %w", err)
	}
	sum := sha256.Sum256(content)

	return path, ReadRecord{
		MtimeUnixNano: info.ModTime().UnixNano(),
		Size:          info.Size(),
		Hash:          hex.EncodeToString(sum[:]),
	}, nil
}

func canonicalExistingPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}

	return filepath.Clean(path)
}

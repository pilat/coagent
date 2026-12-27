package shellenv

import (
	"fmt"
	"os"
	"path/filepath"
)

func cacheRoot() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve user cache dir: %w", err)
	}

	dir := filepath.Join(base, "coagent", "shellenv")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create shell snapshot root: %w", err)
	}

	return dir, nil
}

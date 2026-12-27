package processsupervisor

import (
	"path/filepath"
	"strings"
)

func isolatedGuardianEnv(environ []string, home string) []string {
	keys := []string{"HOME", "USERPROFILE", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"}
	replaced := make(map[string]bool, len(keys))
	for _, key := range keys {
		replaced[key] = true
	}

	result := make([]string, 0, len(environ)+len(keys))
	for _, entry := range environ {
		key, _, _ := strings.Cut(entry, "=")
		if !replaced[key] {
			result = append(result, entry)
		}
	}

	values := []string{
		home,
		home,
		filepath.Join(home, ".cache"),
		filepath.Join(home, ".config"),
		filepath.Join(home, ".local", "share"),
		filepath.Join(home, ".local", "state"),
	}
	for i, key := range keys {
		result = append(result, key+"="+values[i])
	}

	return result
}

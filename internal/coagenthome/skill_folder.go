package coagenthome

import (
	"fmt"
	"os"
)

// OpenSkillFolder follows the operator's own link to a global skill, or to all of them, and no link beyond it:
// where the operator's link leads, a box may have placed the next one.
func OpenSkillFolder(name string) (*os.Root, error) {
	path, err := globalPath(skillsDirName, name)
	if err != nil {
		return nil, err
	}

	held, err := openWithoutLinks(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = held.Close() }()

	root, err := os.OpenRoot(heldPath(held))
	if err != nil {
		return nil, fmt.Errorf("open skill folder %s: %w", path, err)
	}

	return root, nil
}

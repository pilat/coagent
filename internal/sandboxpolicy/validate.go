package sandboxpolicy

import (
	"errors"
	"fmt"
	"path/filepath"
)

func validateRule(rule Rule) error {
	action, path, err := ruleActionPath(rule)
	if err != nil {
		return err
	}

	if action == ActionDeny && rule.Mode != "" {
		return errors.New("mode is only valid on an allow rule")
	}

	if rule.Mode != "" && rule.Mode != ModeReadOnly && rule.Mode != ModeReadWrite {
		return fmt.Errorf("mode %q must be %q or %q", rule.Mode, ModeReadOnly, ModeReadWrite)
	}

	return validateRulePath(path)
}

func validateRulePath(path string) error {
	placeholder, err := placeholderPath(path)
	if err != nil {
		return err
	}

	if !filepath.IsAbs(placeholder) {
		return fmt.Errorf("path %q must be absolute or start with ~/", path)
	}

	return rejectDotDot(path)
}

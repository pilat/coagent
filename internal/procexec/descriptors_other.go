//go:build !linux

package procexec

import "errors"

// CloseDescriptorsOnExec refuses unsupported daemon descriptor preparation.
func CloseDescriptorsOnExec() error {
	return errors.New("preparing inherited descriptors requires Linux")
}

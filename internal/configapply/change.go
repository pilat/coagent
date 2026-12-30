package configapply

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/configops"
)

// Change is one edit of config.yaml; exactly one field is set.
type Change struct {
	BoxImage        *string
	PutBoxSecret    *BoxSecret
	RemoveBoxSecret string
}

func (c Change) edit(document []byte) ([]byte, error) {
	values := []string{c.RemoveBoxSecret}
	if c.BoxImage != nil {
		values = append(values, *c.BoxImage)
	}

	if c.PutBoxSecret != nil {
		values = append(values, c.PutBoxSecret.Name)
		values = append(values, c.PutBoxSecret.Hosts...)
	}

	if slices.ContainsFunc(values, func(value string) bool { return strings.Contains(value, maskedText) }) {
		return nil, errMasked
	}

	var err error

	switch {
	case c.BoxImage != nil:
		document, err = configops.SetBoxImage(document, *c.BoxImage)
	case c.PutBoxSecret != nil:
		document, err = configops.PutBoxSecret(document, c.PutBoxSecret.Name, c.PutBoxSecret.Hosts)
	case c.RemoveBoxSecret != "":
		document, err = configops.RemoveBoxSecret(document, c.RemoveBoxSecret)
	default:
		err = errors.New("the change names nothing to change")
	}

	if err != nil {
		return nil, fmt.Errorf("edit config.yaml: %w", err)
	}

	return document, nil
}

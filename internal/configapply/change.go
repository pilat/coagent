package configapply

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
)

// Change is one edit of config.yaml; exactly one field is set.
type Change struct {
	BoxImage         *string
	PutBoxSecret     *BoxSecret
	RemoveBoxSecret  string
	AddBoxSSHName    string
	RemoveBoxSSHName string
	PutProvider      *Provider
	RemoveProvider   string
	// RestoreProvider and RestoreModel put back exactly what the running server uses.
	RestoreProvider string
	PutModel        *Model
	RemoveModel     string
	RestoreModel    string
	DefaultModel    string
}

// CatalogCheck resolves the models of a candidate as a start with it would.
type CatalogCheck func(ctx context.Context, candidate *config.Config) error

func (c Change) edit(document, booted []byte, secrets config.Secrets) ([]byte, error) {
	var err error
	if c.PutProvider != nil {
		if err := c.PutProvider.checkKey(parsedOrNil(document), secrets); err != nil {
			return nil, err
		}
	}

	switch {
	case c.BoxImage != nil:
		document, err = configops.SetBoxImage(document, *c.BoxImage)
	case c.PutBoxSecret != nil:
		document, err = configops.PutBoxSecret(document, c.PutBoxSecret.Name, c.PutBoxSecret.Hosts)
	case c.RemoveBoxSecret != "":
		document, err = configops.RemoveBoxSecret(document, c.RemoveBoxSecret)
	case c.AddBoxSSHName != "":
		document, err = configops.AddBoxSSHName(document, c.AddBoxSSHName)
	case c.RemoveBoxSSHName != "":
		document, err = configops.RemoveBoxSSHName(document, c.RemoveBoxSSHName)
	case c.PutProvider != nil:
		document, err = c.PutProvider.put(document)
	case c.RemoveProvider != "":
		document, err = configops.RemoveProvider(document, c.RemoveProvider)
	case c.RestoreProvider != "":
		document, err = configops.RestoreProvider(document, booted, c.RestoreProvider)
	case c.PutModel != nil:
		document, err = configops.PutModel(document, configops.ModelEdit(*c.PutModel))
	case c.RemoveModel != "":
		document, err = configops.RemoveModel(document, c.RemoveModel)
	case c.RestoreModel != "":
		document, err = configops.RestoreModel(document, booted, c.RestoreModel)
	case c.DefaultModel != "":
		document, err = configops.SetDefaultModel(document, c.DefaultModel)
	default:
		err = errors.New("the change names nothing to change")
	}

	if err != nil {
		return nil, fmt.Errorf("edit config.yaml: %w", err)
	}

	return document, nil
}

func (c Change) touchesModels() bool {
	return c.PutProvider != nil || c.RemoveProvider != "" || c.RestoreProvider != "" ||
		c.PutModel != nil || c.RemoveModel != "" || c.RestoreModel != "" || c.DefaultModel != ""
}

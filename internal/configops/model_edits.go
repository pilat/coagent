package configops

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/config"
)

const (
	providersSection = "providers"
	modelsSection    = "models"
)

// ProviderEdit is a provider as it should be; a nil field keeps what the file has, an empty one is removed.
type ProviderEdit struct {
	Name   string
	Driver string
	// KeySecret names an entry of the secrets file; a key itself never comes this way.
	KeySecret *string
	BaseURL   *string
	SAFile    *string
	Catalog   *string
}

// ModelEdit holds the fields of a model that a client may change; every other field of the file stays.
type ModelEdit struct {
	ID         string
	Provider   string
	Tags       []string
	TimeoutSec int
}

// PutProvider adds a provider or changes the one with this name.
func PutProvider(doc []byte, edit ProviderEdit) ([]byte, error) {
	if strings.TrimSpace(edit.Name) == "" {
		return nil, errors.New("a provider needs a name")
	}

	key, err := keyReference(edit.KeySecret)
	if err != nil {
		return nil, err
	}

	return editSection(doc, providersSection, edit.Name, func(providers *yaml.Node) error {
		provider, err := child(providers, edit.Name)
		if err != nil {
			return err
		}

		setField(provider, "driver", &edit.Driver)
		setField(provider, "api_key", key)
		setField(provider, "base_url", edit.BaseURL)
		setField(provider, "sa_file", edit.SAFile)
		setField(provider, "catalog", edit.Catalog)

		return nil
	})
}

// RemoveProvider leaves the models alone: validation refuses a file whose model has lost its provider.
func RemoveProvider(doc []byte, name string) ([]byte, error) {
	return editSection(doc, providersSection, name, func(providers *yaml.Node) error {
		if !removeEntry(providers, name) {
			return fmt.Errorf("there is no provider %q", name)
		}

		return nil
	})
}

// PutModel adds a model at the end of the list or changes the one with this id.
func PutModel(doc []byte, edit ModelEdit) ([]byte, error) {
	if strings.TrimSpace(edit.ID) == "" {
		return nil, errors.New("a model needs an id")
	}

	return editModels(doc, edit.ID, func(models *yaml.Node) error {
		i := modelIndex(models, edit.ID)
		if i < 0 {
			i = len(models.Content)
			models.Content = append(models.Content, &yaml.Node{Kind: yaml.MappingNode})
			setField(models.Content[i], "id", &edit.ID)
		}

		model := models.Content[i]
		setField(model, "provider", &edit.Provider)

		if edit.TimeoutSec > 0 {
			seconds := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(edit.TimeoutSec)}
			setEntry(model, "timeout_sec", seconds)
		} else {
			removeEntry(model, "timeout_sec")
		}

		if len(edit.Tags) > 0 {
			setList(model, "tags", edit.Tags)
		} else {
			removeEntry(model, "tags")
		}

		return nil
	})
}

// RemoveModel keeps at least one model, because a run needs one.
func RemoveModel(doc []byte, id string) ([]byte, error) {
	return editModels(doc, id, func(models *yaml.Node) error {
		i := modelIndex(models, id)
		if i < 0 {
			return fmt.Errorf("there is no model %q", id)
		}

		if len(models.Content) == 1 {
			return errors.New("this is the only model, and runs need one; add another model first")
		}

		models.Content = slices.Delete(models.Content, i, i+1)

		return nil
	})
}

// SetDefaultModel moves the model to the head of the list, which is what makes it the default.
func SetDefaultModel(doc []byte, id string) ([]byte, error) {
	return editModels(doc, id, func(models *yaml.Node) error {
		i := modelIndex(models, id)
		if i < 0 {
			return fmt.Errorf("there is no model %q", id)
		}

		model := models.Content[i]
		models.Content = slices.Insert(slices.Delete(models.Content, i, i+1), 0, model)

		return nil
	})
}

func editModels(doc []byte, id string, edit func(models *yaml.Node) error) ([]byte, error) {
	return editSection(doc, modelsSection, id, func(models *yaml.Node) error {
		// A section that was missing or empty comes as a mapping.
		if models.Kind == yaml.MappingNode && len(models.Content) == 0 {
			models.Kind = yaml.SequenceNode
			models.Tag = ""
		}

		if models.Kind != yaml.SequenceNode {
			return sectionShapeError(modelsSection)
		}

		return edit(models)
	})
}

// topSection is an empty node where the document lacks the section.
func topSection(doc []byte, name string) *yaml.Node {
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil || len(root.Content) == 0 {
		return &yaml.Node{}
	}

	_, section := mappingEntry(root.Content[0], name)
	if section == nil {
		return &yaml.Node{}
	}

	return section
}

// keyReference refuses anything but a name without quoting it: it may be a key pasted into the wrong place.
func keyReference(secret *string) (*string, error) {
	if secret == nil || *secret == "" {
		return secret, nil
	}

	reference := "${" + *secret + "}"
	if _, ok := config.ReferenceName(reference); !ok {
		return nil, errors.New("the key of a provider is the name of an entry of the secrets file")
	}

	return &reference, nil
}

func modelIndex(models *yaml.Node, id string) int {
	return slices.IndexFunc(models.Content, func(model *yaml.Node) bool {
		_, value := mappingEntry(model, "id")

		return value != nil && value.Value == id
	})
}

// setField writes a scalar; nil changes nothing and "" removes the field.
func setField(parent *yaml.Node, name string, value *string) {
	if value == nil {
		return
	}

	if *value == "" {
		removeEntry(parent, name)

		return
	}

	// An equal value keeps the way it is quoted.
	if _, current := mappingEntry(parent, name); current == nil || current.Value != *value {
		node := &yaml.Node{}
		node.SetString(*value)
		setEntry(parent, name, node)
	}
}

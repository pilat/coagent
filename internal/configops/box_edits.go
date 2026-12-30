package configops

import (
	"errors"

	"gopkg.in/yaml.v3"
)

const (
	boxSection    = "box"
	boxImageKey   = "image"
	boxSecretsKey = "secrets"
)

// SetBoxImage names the image of new boxes; an empty one returns to the default.
func SetBoxImage(doc []byte, image string) ([]byte, error) {
	return editSection(doc, boxSection, "", func(box *yaml.Node) error {
		if image == "" {
			removeEntry(box, boxImageKey)

			return nil
		}

		setEntry(box, boxImageKey, scalar(image))

		return nil
	})
}

// PutBoxSecret adds a secret of the boxes or replaces the hosts of one.
func PutBoxSecret(doc []byte, name string, hosts []string) ([]byte, error) {
	return editSection(doc, boxSection, "", func(box *yaml.Node) error {
		secrets, err := child(box, boxSecretsKey)
		if err != nil {
			return err
		}

		setList(secrets, name, hosts)

		return nil
	})
}

// RemoveBoxSecret takes a secret from the boxes; its value stays in the secrets file.
func RemoveBoxSecret(doc []byte, name string) ([]byte, error) {
	return editSection(doc, boxSection, "", func(box *yaml.Node) error {
		secrets, err := child(box, boxSecretsKey)
		if err != nil {
			return err
		}

		if !removeEntry(secrets, name) {
			return errors.New("box.secrets has no such entry")
		}

		if len(secrets.Content) == 0 {
			removeEntry(box, boxSecretsKey)
		}

		return nil
	})
}

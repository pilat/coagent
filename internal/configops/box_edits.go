package configops

import (
	"errors"
	"slices"

	"gopkg.in/yaml.v3"
)

const (
	boxSection    = "box"
	boxImageKey   = "image"
	boxSecretsKey = "secrets"
	boxSSHKey     = "ssh"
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

// AddBoxSSHName leaves a name that is there already in its place.
func AddBoxSSHName(doc []byte, name string) ([]byte, error) {
	added := scalar(name)

	return editBoxSSH(doc, func(names *yaml.Node) error {
		if !slices.ContainsFunc(names.Content, matchesSSHName(added.Value)) {
			names.Content = append(names.Content, added)
		}

		return nil
	})
}

// RemoveBoxSSHName takes a name from the boxes, also one that is listed twice.
func RemoveBoxSSHName(doc []byte, name string) ([]byte, error) {
	return editBoxSSH(doc, func(names *yaml.Node) error {
		before := len(names.Content)
		names.Content = slices.DeleteFunc(names.Content, matchesSSHName(name))

		if len(names.Content) == before {
			return errors.New("box.ssh has no such entry")
		}

		return nil
	})
}

func matchesSSHName(name string) func(*yaml.Node) bool {
	return func(entry *yaml.Node) bool {
		var value string
		return entry.Decode(&value) == nil && value != "" && value == name
	}
}

func editBoxSSH(doc []byte, edit func(names *yaml.Node) error) ([]byte, error) {
	return editSection(doc, boxSection, "", func(box *yaml.Node) error {
		if _, merge := mappingEntry(box, "<<"); merge != nil {
			return sectionShapeError(boxSection)
		}

		if _, existing := mappingEntry(box, boxSSHKey); existing != nil && existing.Anchor != "" {
			return sectionShapeError(boxSection)
		}

		names, err := child(box, boxSSHKey)
		if err != nil {
			return err
		}

		if err := asList(names, boxSection); err != nil {
			return err
		}

		if err := edit(names); err != nil {
			return err
		}

		if len(names.Content) == 0 {
			removeEntry(box, boxSSHKey)
		}

		return nil
	})
}

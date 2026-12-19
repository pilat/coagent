package config

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

// IsCredentialKey identifies fields whose values the credential check must inspect.
func IsCredentialKey(key string) bool {
	return key == "api_key" || key == "bot_token"
}

// ReadCredentials returns recognized credential values and whether every document decoded.
func ReadCredentials(document []byte) ([]Credential, bool) {
	decoder := yaml.NewDecoder(bytes.NewReader(document))
	var credentials []Credential

	for {
		var node yaml.Node

		if err := decoder.Decode(&node); err != nil {
			return credentials, errors.Is(err, io.EOF)
		}

		readCredentialNode(&node, "", &credentials)
	}
}

func readCredentialNode(node *yaml.Node, field string, credentials *[]Credential) {
	if node.Kind != yaml.MappingNode {
		for _, child := range node.Content {
			readCredentialNode(child, field, credentials)
		}

		return
	}

	for i := 0; i < len(node.Content); i += 2 {
		if field == "managers" && credentialText(node.Content[i]) == "id" {
			field = "managers." + credentialText(node.Content[i+1])
		}
	}

	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		if key.Kind == yaml.AliasNode {
			key = key.Alias
		}

		path := strings.TrimPrefix(field+"."+key.Value, ".")
		if IsCredentialKey(key.Value) {
			*credentials = append(*credentials, Credential{
				Field: path,
				Value: credentialText(node.Content[i+1]),
			})
		} else {
			readCredentialNode(node.Content[i+1], path, credentials)
		}

		readCredentialNode(node.Content[i], field, credentials)
	}
}

func credentialText(node *yaml.Node) string {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}

	if node.Kind == yaml.ScalarNode {
		return node.Value
	}

	return node.ShortTag()
}

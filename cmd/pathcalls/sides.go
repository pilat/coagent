package main

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

const archFile = ".go-arch-lint.yml"

type architecture struct {
	Components map[string]map[string]yaml.Node `yaml:"components"`
	Deps       map[string]map[string]yaml.Node `yaml:"deps"`
}

func agentPackages() (map[string]bool, error) {
	body, err := os.ReadFile(archFile)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", archFile, err)
	}

	var config architecture
	if err := yaml.Unmarshal(body, &config); err != nil {
		return nil, fmt.Errorf("parse %s: %w", archFile, err)
	}

	owners := make(map[string]string)

	for name, component := range config.Components {
		paths, err := names(component["in"])
		if err != nil {
			return nil, err
		}

		for _, path := range paths {
			if strings.ContainsAny(path.Value, "*?[{") {
				return nil, fmt.Errorf("%s:%d: ratchet needs directory names", archFile, path.Line)
			}

			owners[path.Value] = name
		}
	}

	agent := owners["internal/agent"]

	edges, ok := config.Deps[agent]["mayDependOn"]
	if agent == "" || !ok || (edges.Kind == yaml.SequenceNode && len(edges.Content) == 0) {
		return nil, fmt.Errorf("%s: ratchet cannot tell which side internal/agent is on", archFile)
	}

	reached, err := config.reached(agent)
	if err != nil {
		return nil, err
	}

	sides := make(map[string]bool)
	for path, owner := range owners {
		sides[path] = reached[owner]
	}

	return sides, nil
}

func (a architecture) reached(agent string) (map[string]bool, error) {
	reached := make(map[string]bool)

	pending := []string{agent}
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]

		if reached[name] {
			continue
		}

		reached[name] = true

		if node, ok := a.Deps[name]["mayDependOn"]; ok {
			next, err := names(node)
			if err != nil {
				return nil, err
			}

			for _, dependency := range next {
				pending = append(pending, dependency.Value)
			}
		}
	}

	return reached, nil
}

func names(node yaml.Node) ([]*yaml.Node, error) {
	if node.Kind == yaml.ScalarNode {
		return []*yaml.Node{&node}, nil
	}

	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s:%d: expected a name or list of names", archFile, node.Line)
	}

	for _, value := range node.Content {
		if value.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("%s:%d: expected a name", archFile, value.Line)
		}
	}

	return node.Content, nil
}

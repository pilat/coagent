package loader

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/sessionwire"
)

// LoadSubagents overlays project files on the server's sources in rising precedence.
func (s *Service) LoadSubagents(sources []sessionwire.SourceFile, workDir string) error {
	s.subagents = make(map[string]*Subagent)
	project, err := readProject(workDir, []string{
		projectCoagentAgentsDir(workDir),
		projectAgentsDir(workDir),
	}, sessionwire.ReadSubagentFiles)

	for _, source := range append(sources, project...) {
		item, parseErr := parseSubagentFile(source)
		if parseErr != nil {
			continue
		}

		item.Name = sourceName(item.Name, source)
		s.subagents[item.Name] = item
	}

	return err
}

func parseSubagentFile(source sessionwire.SourceFile) (*Subagent, error) {
	frontmatter, content, err := parseFrontmatter(bytes.NewReader(source.Content), source.Path)
	if err != nil {
		return nil, err
	}

	agent := &Subagent{
		Path:   source.Path,
		Prompt: content,
	}

	if len(frontmatter) > 0 {
		if err := yaml.Unmarshal(frontmatter, agent); err != nil {
			return nil, fmt.Errorf("invalid frontmatter in %s: %w", source.Path, err)
		}
	}

	return agent, nil
}

func (s *Service) GetSubagent(name string) *Subagent {
	return s.subagents[name]
}

// ListSubagents returns all loaded subagents sorted by name for stable ordering.
func (s *Service) ListSubagents() []*Subagent {
	subagents := make([]*Subagent, 0, len(s.subagents))
	for _, sa := range s.subagents {
		subagents = append(subagents, sa)
	}

	slices.SortFunc(subagents, func(a, b *Subagent) int { return cmp.Compare(a.Name, b.Name) })

	return subagents
}

// RegisterSubagent adds a subagent directly, bypassing filesystem discovery.
func (s *Service) RegisterSubagent(subagent *Subagent) {
	s.subagents[subagent.Name] = subagent
}

package loader

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/sessionwire"
)

// LoadSkills overlays project files on the server's sources in rising precedence.
func (s *Service) LoadSkills(sources []sessionwire.SourceFile, projectID int64, workDir string) error {
	s.skills = make(map[string]*Skill)
	project, err := readProject(workDir, []string{
		projectAgentsSkillsDir(workDir),
		projectCoagentSkillsDir(workDir),
		projectCommandsDir(workDir),
		projectSkillsDir(workDir),
	}, sessionwire.ReadSkillFiles)

	for _, source := range append(sources, project...) {
		item, parseErr := parseSkillFile(source)
		if parseErr != nil {
			continue
		}

		item.Name = sourceName(item.Name, source)
		item.Folder = newSkillFolder(projectID, item.Name, source)
		s.skills[item.Name] = item
	}

	return err
}

func parseSkillFile(source sessionwire.SourceFile) (*Skill, error) {
	frontmatter, content, err := parseFrontmatter(bytes.NewReader(source.Content), source.Path)
	if err != nil {
		return nil, err
	}

	skill := &Skill{
		Path:    source.Path,
		Content: content,
	}

	if len(frontmatter) > 0 {
		if err := yaml.Unmarshal(frontmatter, skill); err != nil {
			return nil, fmt.Errorf("invalid frontmatter in %s: %w", source.Path, err)
		}
	}

	return skill, nil
}

func (s *Service) GetSkill(name string) *Skill {
	return s.skills[name]
}

// ListSkills returns all loaded skills sorted by name for stable ordering.
func (s *Service) ListSkills() []*Skill {
	skills := make([]*Skill, 0, len(s.skills))
	for _, sk := range s.skills {
		skills = append(skills, sk)
	}

	slices.SortFunc(skills, func(a, b *Skill) int { return cmp.Compare(a.Name, b.Name) })

	return skills
}

func (s *Service) ListUserInvocableSkills() []*Skill {
	skills := make([]*Skill, 0)
	for _, sk := range s.skills {
		if sk.IsUserInvocable() {
			skills = append(skills, sk)
		}
	}

	slices.SortFunc(skills, func(a, b *Skill) int { return cmp.Compare(a.Name, b.Name) })

	return skills
}

// ListModelInvocableSkills returns model-visible skills sorted by name.
func (s *Service) ListModelInvocableSkills() []*Skill {
	skills := make([]*Skill, 0)
	for _, sk := range s.skills {
		if sk.IsModelInvocable() {
			skills = append(skills, sk)
		}
	}

	slices.SortFunc(skills, func(a, b *Skill) int { return cmp.Compare(a.Name, b.Name) })

	return skills
}

// RegisterSkill adds a skill directly, bypassing filesystem discovery.
func (s *Service) RegisterSkill(skill *Skill) {
	s.skills[skill.Name] = skill
}

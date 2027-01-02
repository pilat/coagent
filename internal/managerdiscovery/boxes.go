package managerdiscovery

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
)

// ListBoxes names the project of every existing box and leaves out a box whose project is not registered.
func (s *Service) ListBoxes(ctx context.Context) (*controllerapi.BoxListData, error) {
	boxes, err := s.environments.ListBoxes(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", controllerapi.ErrDockerUnavailable, err)
	}

	rows, err := s.backend.ListProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the projects of the boxes: %w", err)
	}

	projects := make(map[int64]sessionstore.ProjectRow, len(rows))
	for _, row := range rows {
		projects[row.ID] = row
	}

	result := &controllerapi.BoxListData{DefaultBoxImage: s.boxConfig().ImageName()}

	for _, box := range boxes {
		project, registered := projects[box.ProjectID]
		if !registered {
			continue
		}

		result.Boxes = append(result.Boxes, controllerapi.BoxInfo{
			WorkDir:     project.WorkDir,
			ProjectName: project.Name,
			ForImage:    box.ForImage,
			Image:       box.Image,
			Running:     box.Running,
			ContainerID: box.ContainerID,
		})
	}

	return result, nil
}

// ListSecrets returns the names and hosts of box.secrets, ordered by name. The section holds no value.
func (s *Service) ListSecrets(context.Context) ([]controllerapi.SecretInfo, error) {
	hosts := s.boxConfig().Secrets
	secrets := make([]controllerapi.SecretInfo, 0, len(hosts))

	for _, name := range slices.Sorted(maps.Keys(hosts)) {
		secrets = append(secrets, controllerapi.SecretInfo{Name: name, Hosts: hosts[name]})
	}

	return secrets, nil
}

func (s *Service) boxConfig() config.BoxConfig {
	if unified := s.unifiedConfig(); unified != nil {
		return unified.Box
	}

	return config.BoxConfig{}
}

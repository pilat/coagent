package environment

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/logger"
)

// Only the image may hold a space, so it comes last.
const boxListing = "{{.Names}} {{.State}} {{.Image}}"

// BoxState is what Docker reports about a project's existing box.
type BoxState struct {
	ProjectID int64
	Image     string
	Running   bool
}

// ListBoxes reports the boxes of this coagent home and changes nothing.
func (s *svc) ListBoxes(ctx context.Context) ([]BoxState, error) {
	home, err := coagenthome.Dir()
	if err != nil {
		return nil, fmt.Errorf("resolve coagent home of the boxes: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()

	listing, err := s.docker.call(ctx,
		"ps", "--all", "--no-trunc", "--filter", boxHomeFilter(home), "--format", boxListing)
	if err != nil {
		return nil, errors.New(logger.Redact(err.Error()))
	}

	var boxes []BoxState

	for line := range strings.Lines(listing) {
		name, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")

		state, image, _ := strings.Cut(rest, " ")
		if strings.TrimSpace(name) == "" || strings.TrimSpace(state) == "" || strings.TrimSpace(image) == "" {
			return nil, errors.New("docker returned an invalid box listing")
		}

		projectID, ours := projectOfBox(home, name)
		if !ours {
			continue
		}

		boxes = append(boxes, BoxState{
			ProjectID: projectID,
			Image:     image,
			Running:   state == "running",
		})
	}

	return boxes, nil
}

func projectOfBox(home, name string) (int64, bool) {
	_, id, _ := strings.CutLast(name, "-")
	projectID, err := strconv.ParseInt(id, 10, 64)

	return projectID, err == nil && boxName(home, projectID) == name
}

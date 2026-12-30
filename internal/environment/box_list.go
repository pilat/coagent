package environment

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/logger"
)

// Only the image may hold a space, so it comes last.
const boxListing = `{{.Names}} {{.State}} {{.Label "` + boxImageLabel + `"}} {{.Image}}`

// BoxState is what Docker reports about an existing box.
type BoxState struct {
	ProjectID int64
	// ForImage is the image as pipelines name it; empty for the project's box for the default image.
	ForImage string
	Image    string
	Running  bool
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

		state, rest, _ := strings.Cut(rest, " ")
		named, image, _ := strings.Cut(rest, " ")

		if strings.TrimSpace(name) == "" || strings.TrimSpace(state) == "" || strings.TrimSpace(image) == "" {
			return nil, errors.New("docker returned an invalid box listing")
		}

		projectID, ours := projectOfBox(home, name, named)
		if !ours {
			continue
		}

		boxes = append(boxes, BoxState{
			ProjectID: projectID,
			ForImage:  named,
			Image:     image,
			Running:   state == "running",
		})
	}

	return boxes, nil
}

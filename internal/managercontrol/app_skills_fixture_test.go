package managercontrol

import (
	"context"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (*appTestBackend) Skills(context.Context, int64) ([]controllerapi.ConfigSkillInfo, error) {
	return nil, nil
}

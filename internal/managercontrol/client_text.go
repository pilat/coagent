package managercontrol

import "github.com/pilat/coagent/internal/controllerapi"

const (
	clientTextRunes          = 4000
	clientToolResultRunes    = 400
	clientResultPreviewRunes = 200
)

func (c *controller) subagentText(role, text string) (string, bool) {
	width := clientTextRunes
	if role == controllerapi.MessageRoleTool {
		width = clientToolResultRunes
	}

	return c.app.backend.ClientText(text, width)
}

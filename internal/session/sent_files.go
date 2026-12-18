package session

import (
	"fmt"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func appendSentFiles(c *sessionwire.Commit, callID string, files []tool.SentFile) {
	for i, file := range files {
		c.Outputs = append(c.Outputs, sessionwire.Output{
			Type:        sessionwire.OutputMessage,
			Content:     logger.Redact(file.Text),
			Key:         fmt.Sprintf("tool:%s:file:%d", callID, i),
			PersistOnly: true,
			MessageRef:  -1,
			Attributes: map[string]any{
				sessionwire.OutputAttributeFile: sessionwire.File{Path: file.Path, Size: file.Size},
			},
		})
	}
}

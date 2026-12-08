package session

import (
	"fmt"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/tool"
)

func appendSentFiles(c *sessionstore.Commit, callID string, files []tool.SentFile) {
	for i, file := range files {
		c.Outputs = append(c.Outputs, sessionstore.Output{
			Type:        sessionstore.OutputMessage,
			Content:     logger.Redact(file.Text),
			Key:         fmt.Sprintf("tool:%s:file:%d", callID, i),
			PersistOnly: true,
			MessageRef:  -1,
			Attributes: map[string]any{
				sessionstore.OutputAttributeFile: sessionstore.File{Path: file.Path, Size: file.Size},
			},
		})
	}
}

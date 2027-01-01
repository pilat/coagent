package sessionstore

import (
	"strings"

	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	outputKindAnswer    = "answer"
	outputKindStep      = "step"
	outputKindSent      = "sent"
	outputKindScheduled = "scheduled"
	outputKindNotice    = "notice"
	outputKindClosed    = "closed"
)

func outputKind(kind sessionwire.OutputType, key string) string {
	switch {
	case kind == sessionwire.OutputSessionClosed:
		return outputKindClosed
	case strings.HasPrefix(key, "message:") && strings.HasSuffix(key, ":"+sessionwire.OutputPhaseFinal):
		return outputKindAnswer
	case strings.HasPrefix(key, "message:") && strings.HasSuffix(key, ":"+sessionwire.OutputPhaseReply):
		return outputKindStep
	case strings.HasPrefix(key, "input:") && strings.HasSuffix(key, ":sent"):
		return outputKindSent
	case strings.HasPrefix(key, "schedule:") && strings.HasSuffix(key, ":announcement"):
		return outputKindScheduled
	default:
		return outputKindNotice
	}
}

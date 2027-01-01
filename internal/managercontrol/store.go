package managercontrol

import (
	"context"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Store is the persistence view required by managercontrol.
type Store interface { //nolint:interfacebloat // Manager reads and chat state share one persistence boundary.
	GetSession(context.Context, int64) (*sessionwire.SessionRecord, error)
	ReplacementChain(context.Context, int64) ([]int64, error)
	ListSessions(context.Context) ([]*sessionwire.SessionRecord, error)
	ListProjects(context.Context) ([]sessionstore.ProjectRow, error)
	GetOrCreateProject(context.Context, string) (int64, error)
	GetProjectWorkDir(context.Context, int64) (string, error)
	GetProjectName(context.Context, int64) (string, error)
	ChatProject(ctx context.Context, sessionID int64) (sessionstore.ProjectRow, bool, error)
	ChatFocus(context.Context, string, string) (int64, error)
	ChatCursor(context.Context, string, string) (int64, int64, bool, error)
	ChatEntry(context.Context, int64, int) ([]sessionstore.ChatOutput, int64, error)
	EnterChat(context.Context, string, string, int64, int64) (bool, error)
	AdvanceChat(context.Context, string, string, int64, int64) (bool, error)
	BindChat(context.Context, string, string) error
	SetChatFocus(context.Context, string, string, int64) error
	SetSessionTitle(context.Context, int64, string) error
	OrchestratorMode(context.Context, int64) (bool, error)
	SetOrchestrator(context.Context, int64, bool) (bool, error)
	ResetChatFocus(context.Context, string, string, int64) (bool, error)
	ChatOutputs(context.Context, int64, int64, int) ([]sessionstore.ChatOutput, error)
	ChatOutputsBefore(context.Context, int64, int64, int) ([]sessionstore.ChatOutput, bool, error)
	ChatSessions(context.Context) ([]sessionstore.ChatSession, error)
	SubagentTree(context.Context, int64) ([]sessionstore.SubagentNode, error)
	SessionInputs(context.Context, int64, int64, int) ([]sessionstore.SessionInput, bool, error)
	SubagentMessages(context.Context, int64, int64, int) ([]sessionstore.SubagentMessage, bool, error)
}

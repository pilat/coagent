package managercontrol

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// A client sees a subagent as running for both active link states; queued is the runner's admission
// wait, never a link state, and a killed child session reads as killed unless its result already landed.
func TestSubagentState_ActiveLinksRunUnlessWaitingForAdmission(t *testing.T) {
	for _, tt := range []struct {
		link   string
		killed bool
		queued bool
		want   string
	}{
		{link: "spawned", want: controllerapi.SubagentRunning},
		{link: "running", want: controllerapi.SubagentRunning},
		{link: "spawned", queued: true, want: controllerapi.SubagentQueued},
		{link: "running", queued: true, want: controllerapi.SubagentQueued},
		{link: "completed", queued: true, want: controllerapi.SubagentCompleted},
		{link: "error", want: controllerapi.SubagentFailed},
		{link: "stopped", want: controllerapi.SubagentStopped},
		{link: "killed", want: controllerapi.SubagentKilled},
		{link: "running", killed: true, want: controllerapi.SubagentKilled},
		{link: "stopped", killed: true, want: controllerapi.SubagentKilled},
		{link: "completed", killed: true, want: controllerapi.SubagentCompleted},
		{link: "error", killed: true, want: controllerapi.SubagentFailed},
		{link: "runn", want: ""},
	} {
		node := sessionstore.SubagentNode{LinkState: tt.link, Killed: tt.killed}
		assert.Equal(t, tt.want, subagentState(node, tt.queued), "link %s killed=%v queued=%v",
			tt.link, tt.killed, tt.queued)
	}
}

func TestSessionInputInfo_NamesTheSender(t *testing.T) {
	control := &controller{app: &service{backend: &chatTestBackend{}}}

	for _, tt := range []struct {
		name     string
		row      sessionstore.SessionInput
		sender   string
		senderID string
		session  int64
	}{
		{name: "manager human", row: sessionstore.SessionInput{
			Source:      sessionwire.InputSourceUser,
			DeliveryKey: "user:telegram:42",
		}, sender: controllerapi.InputSenderHuman, senderID: "telegram"},
		{name: "legacy human key", row: sessionstore.SessionInput{
			Source:      sessionwire.InputSourceUser,
			DeliveryKey: "user:42",
		}, sender: controllerapi.InputSenderHuman},
		{
			name: "keyless human", row: sessionstore.SessionInput{Source: sessionwire.InputSourceUser},
			sender: controllerapi.InputSenderHuman,
		},
		{name: "app", row: sessionstore.SessionInput{
			Source: sessionwire.InputSourceUser, SenderApp: "bot",
			DeliveryKey: "user:bot:1",
		}, sender: controllerapi.InputSenderApp, senderID: "bot"},
		{name: "orchestrator", row: sessionstore.SessionInput{
			Source:          sessionwire.InputSourceAgent,
			SenderSessionID: 9,
		}, sender: controllerapi.InputSenderSession, session: 9},
		{
			name: "schedule", row: sessionstore.SessionInput{Source: sessionwire.InputSourceSchedule},
			sender: controllerapi.InputSenderSchedule,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			info := control.sessionInputInfo(tt.row)
			assert.Equal(t, tt.sender, info.Sender)
			assert.Equal(t, tt.senderID, info.SenderID)
			assert.Equal(t, tt.session, info.SenderSessionID)
		})
	}
}

func (*chatTestBackend) MaskClientText(text string) string {
	return text
}

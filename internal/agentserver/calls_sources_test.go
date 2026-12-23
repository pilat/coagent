package agentserver

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldSkillSources struct {
	entered chan struct{}
	release chan struct{}
}

func TestRun_WaitIsNotHeldByASkillList(t *testing.T) {
	f := newSourcesProtocolFixture(t, nil)
	marketplaces := heldSkillSources{entered: make(chan struct{}), release: make(chan struct{})}
	f.server.sources.marketplaces = marketplaces
	t.Cleanup(func() { closeOnceSignal(marketplaces.release) })
	f.server.OpenRun(f.root, grantModelChoice("m"))
	run := f.server.Activate(f.root, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: f.root}}, true, true)
	loaded := deadlineCall(func() error {
		_, err := f.client.LoadSources(t.Context(), &agentv1.LoadSourcesRequest{SessionId: f.root})
		return err
	})
	awaitProtocolSignal(t, marketplaces.entered)
	control := agentv1connect.NewAgentServiceClient(bearerClient(socketTransport(t, f.server), f.token))
	_, err := control.ReportRunEnd(t.Context(), &agentv1.ReportRunEndRequest{SessionId: f.root})
	require.NoError(t, err)
	joined := deadlineCall(func() error {
		_, err := run.Wait(t.Context())
		return err
	})
	select {
	case err := <-joined:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("a skill list held the run's end")
	}
	close(marketplaces.release)
	require.NoError(t, <-loaded)
	f.server.End(f.token, ErrAgentEnded)
}

func (s heldSkillSources) Sources(context.Context) ([]sessionwire.SourceFile, []sessionwire.SourceFile) {
	close(s.entered)
	<-s.release
	return nil, nil
}

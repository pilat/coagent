package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestScenario_AStopEndsAWaitingSkillList(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	git, waiting := holdOperatorMarketplace(t, h)
	root := h.createRoot(nil)
	client := operatorReadDiscovery(t, h)
	first := make(chan error, 1)
	go func() { first <- requestEmptyReadSkills(t.Context(), t, client, root) }()
	waitForScenarioSignal(t, git.started, "marketplace pull held")
	second := make(chan error, 1)
	go func() { second <- requestEmptyReadSkills(t.Context(), t, client, root) }()
	waitForScenarioSignal(t, waiting, "second list waits for the same marketplace")
	lifecycleInput(h.ctx, t, h.mgr, root, "a turn waits for its sources")
	require.NoError(t, h.mgr.start(h.ctx, root))
	assert.True(t, h.mgr.HasActiveLoop(root))
	assert.EqualValues(t, 1, git.pulls.Load())
	_, err := newTestController(h.mgr).ForManager("alpha").StopSession(t.Context(),
		controllerapi.SessionStopData{SessionID: root})
	require.NoError(t, err)
	require.NoError(t, receiveRetirementValue(t, first))
	require.NoError(t, receiveRetirementValue(t, second))
	list, err := client.ListSkills(t.Context(), &coagentv1.ListSkillsRequest{SessionId: root})
	require.NoError(t, err)
	var names []string
	for _, skill := range list.GetSkills() {
		names = append(names, skill.GetName())
	}
	assert.Equal(t, []string{"guide:market-guide", "read-guide"}, names)
	assert.EqualValues(t, 2, git.pulls.Load(), "a cancelled pull must not count as a refresh")
}

func TestScenario_AStopIsNotHeldByAnotherTreesRefresh(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	git, waiting := holdOperatorMarketplace(t, h)
	firstRoot := h.createRoot(nil)
	secondRoot := h.createRoot(nil)
	client := operatorReadDiscovery(t, h)
	first := make(chan error, 1)
	go func() { first <- requestReadSkills(t.Context(), client, firstRoot) }()
	waitForScenarioSignal(t, git.started, "first tree holds the marketplace pull")
	second := make(chan error, 1)
	go func() { second <- requestEmptyReadSkills(t.Context(), t, client, secondRoot) }()
	waitForScenarioSignal(t, waiting, "second tree waits for the marketplace")
	stopped := make(chan error, 1)
	go func() {
		_, err := newTestController(h.mgr).ForManager("alpha").StopSession(t.Context(),
			controllerapi.SessionStopData{SessionID: secondRoot})
		stopped <- err
	}()
	require.NoError(t, receiveRetirementValue(t, stopped))
	require.NoError(t, receiveRetirementValue(t, second))
	select {
	case err := <-first:
		t.Fatalf("the first tree's held refresh ended early: %v", err)
	default:
	}
	assert.EqualValues(t, 1, git.pulls.Load())
	closeOnce(git.release)
	require.NoError(t, receiveRetirementValue(t, first))
}

func requestEmptyReadSkills(
	ctx context.Context,
	t *testing.T,
	client coagentv1connect.DiscoveryServiceClient,
	root int64,
) error {
	t.Helper()
	list, err := client.ListSkills(ctx, &coagentv1.ListSkillsRequest{SessionId: root})
	assert.Empty(t, list.GetSkills())
	return err
}

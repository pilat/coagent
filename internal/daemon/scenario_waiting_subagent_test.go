package daemon

import (
	"testing"
)

func TestScenario_ASubagentRestartedBesideASlowCallKeepsWaiting(t *testing.T) {
	for _, tc := range []struct {
		name       string
		secondWait bool
	}{
		{name: "first wait"},
		{name: "second wait", secondWait: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWaitingSubagentFixture(t, tc.secondWait, true)
			f.start()
			waitForScenarioSignal(t, f.fetched, "the parallel webfetch request")
			t.Log("status at the cut:", f.session(f.middle).Status)
			f.shutdown()
			next := startAfterWaitHarness(t, f.opts)
			f.assertRecovery(t, next)
		})
	}
}

func TestScenario_ASubagentCutAsItsWaitBeginsKeepsWaiting(t *testing.T) {
	for _, tc := range []struct {
		name       string
		secondWait bool
	}{
		{name: "first wait"},
		{name: "second wait", secondWait: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWaitingSubagentFixture(t, tc.secondWait, false)
			held := f.holdWaitCommit()
			f.start()
			waitForScenarioSignal(t, held, "the suspended commit is held")
			t.Log("status at the cut:", f.session(f.middle).Status)
			opts := f.opts
			opts.dbPath = snapshotAfterWait(t, f.harness)
			f.shutdown()
			next := startAfterWaitHarness(t, opts)
			f.assertRecovery(t, next)
		})
	}
}

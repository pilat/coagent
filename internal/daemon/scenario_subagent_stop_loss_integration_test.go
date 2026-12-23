//go:build integration

package daemon

import "testing"

// The real socket owns this private deadline; moving it would require a production clock seam.
func TestScenario_AStopSubagentCallLetsItsLostAgentLeaveAtTheDeadline(t *testing.T) {
	testSubagentStopLoss(t, "overdue stop")
}

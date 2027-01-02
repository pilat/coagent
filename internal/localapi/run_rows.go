package localapi

import (
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

var (
	runStates = map[controllerapi.RunState]coagentv1.RunState{
		controllerapi.RunRunning:   coagentv1.RunState_RUN_STATE_RUNNING,
		controllerapi.RunSucceeded: coagentv1.RunState_RUN_STATE_SUCCEEDED,
		controllerapi.RunFailed:    coagentv1.RunState_RUN_STATE_FAILED,
		controllerapi.RunStopped:   coagentv1.RunState_RUN_STATE_STOPPED,
	}
	blockStates = map[controllerapi.BlockState]coagentv1.BlockState{
		controllerapi.BlockRunning: coagentv1.BlockState_BLOCK_STATE_RUNNING,
		controllerapi.BlockDone:    coagentv1.BlockState_BLOCK_STATE_DONE,
		controllerapi.BlockFailed:  coagentv1.BlockState_BLOCK_STATE_FAILED,
		controllerapi.BlockStopped: coagentv1.BlockState_BLOCK_STATE_STOPPED,
		controllerapi.BlockSkipped: coagentv1.BlockState_BLOCK_STATE_SKIPPED,
	}
)

func runRow(item controllerapi.Run) *coagentv1.Run {
	return &coagentv1.Run{
		Id: item.ID, PipelineId: item.PipelineID, PipelineName: item.PipelineName,
		WorkDir: item.WorkDir, ProjectName: item.ProjectName, Title: item.Title, Image: item.Image,
		State: runStates[item.State], StartedBy: runStarter(item.StartedBy),
		StartedAt: timestamppb.New(item.StartedAt), EndedAt: timestamp(item.EndedAt),
		Executions: executionRows(item.Executions),
	}
}

func runStarter(startedBy string) coagentv1.RunStarter {
	switch {
	case startedBy == controllerapi.StartedByOperator:
		return coagentv1.RunStarter_RUN_STARTER_OPERATOR
	case startedBy == controllerapi.StartedByChat:
		return coagentv1.RunStarter_RUN_STARTER_PROJECT_CHAT
	case startedBy == controllerapi.StartedBySchedule:
		return coagentv1.RunStarter_RUN_STARTER_SCHEDULE
	case strings.HasPrefix(startedBy, controllerapi.StartedByAppPrefix):
		return coagentv1.RunStarter_RUN_STARTER_APP
	default:
		return coagentv1.RunStarter_RUN_STARTER_UNSPECIFIED
	}
}

func executionRows(list []controllerapi.BlockExecution) []*coagentv1.BlockExecution {
	rows := make([]*coagentv1.BlockExecution, 0, len(list))

	for _, execution := range list {
		row := &coagentv1.BlockExecution{
			Id: execution.ID, Block: execution.Block, State: blockStates[execution.State],
			SessionId: execution.SessionID, Reason: execution.Reason,
			StartedAt: timestamppb.New(execution.StartedAt), EndedAt: timestamp(execution.EndedAt),
			Attempt: int32(execution.Attempt),
			Held:    execution.Held, DeadEnd: execution.DeadEnd, Earlier: execution.Earlier,
			GroupExecutionId: execution.GroupID, Item: int32(execution.Item), Items: execution.Items,
		}
		if execution.ExitStatus != nil {
			status := int32(*execution.ExitStatus)
			row.ExitStatus = &status
		}

		rows = append(rows, row)
	}

	return rows
}

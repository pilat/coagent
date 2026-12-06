package localapi

import (
	"cmp"
	"context"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

var contextPartKinds = map[string]coagentv1.ContextPartKind{
	controllerapi.ContextPartSystemPrompt: coagentv1.ContextPartKind_CONTEXT_PART_KIND_SYSTEM_PROMPT,
	controllerapi.ContextPartTools:        coagentv1.ContextPartKind_CONTEXT_PART_KIND_TOOL_DEFINITIONS,
	controllerapi.ContextPartSummary:      coagentv1.ContextPartKind_CONTEXT_PART_KIND_SUMMARY,
	controllerapi.ContextPartUser:         coagentv1.ContextPartKind_CONTEXT_PART_KIND_USER_MESSAGES,
	controllerapi.ContextPartAssistant:    coagentv1.ContextPartKind_CONTEXT_PART_KIND_ASSISTANT_MESSAGES,
	controllerapi.ContextPartToolCalls:    coagentv1.ContextPartKind_CONTEXT_PART_KIND_TOOL_CALLS,
	controllerapi.ContextPartToolResults:  coagentv1.ContextPartKind_CONTEXT_PART_KIND_TOOL_RESULTS,
	controllerapi.ContextPartImages:       coagentv1.ContextPartKind_CONTEXT_PART_KIND_IMAGES,
	controllerapi.ContextPartRemainder:    coagentv1.ContextPartKind_CONTEXT_PART_KIND_UNMEASURED_OVERHEAD,
}

func (sessionService) GetSessionStatus(
	ctx context.Context,
	req *coagentv1.GetSessionStatusRequest,
) (*coagentv1.GetSessionStatusResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	status, err := author.chat.SessionStatus(ctx, req.GetSessionId())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.GetSessionStatusResponse{
		SessionId: status.SessionID, Context: contextUsage(status.Context),
		PromptTokens: int64(status.PromptTokens), CompletionTokens: int64(status.CompletionTokens),
		CacheReadTokens: int64(status.CacheReadTokens), CacheWriteTokens: int64(status.CacheWriteTokens),
		CostUsd: status.CostUSD, Budget: oneShotBudget(status.Budget),
		SubagentsActive:     int32(status.SubagentsActive),
		SubagentsBackground: int32(status.SubagentsBackground),
		SubagentsTotal:      int32(status.SubagentsTotal),
		Waits:               int32(status.Waits),
		RootIteration:       int64(status.RootIteration), ChildIterations: int64(status.ChildIterations),
		ObservedAt: timestamppb.New(status.ObservedAt), EpisodeStartedAt: optionalTimestamp(status.EpisodeStartedAt),
		Environment: &coagentv1.SessionEnvironment{
			WorkDir: status.Environment.WorkDir, WorktreeRepoRoot: status.Environment.WorktreeRepoRoot,
			Model: status.Environment.Model, Effort: status.Environment.Effort,
			AgentType: status.Environment.AgentType, Orchestrator: status.Environment.Orchestrator,
			SandboxEnabled: status.Environment.SandboxEnabled, McpServers: status.Environment.MCPServers,
			Branch: status.Environment.Branch,
		},
	}

	for _, process := range status.BackgroundProcesses {
		response.BackgroundProcesses = append(response.BackgroundProcesses, &coagentv1.BackgroundProcess{
			Id: process.ID, OwnerSessionId: process.OwnerSessionID, State: process.State,
			StartedAt: timestamppb.New(process.StartedAt), DeadlineAt: timestamppb.New(process.DeadlineAt),
			OutputBytes: process.OutputBytes,
		})
	}

	for _, item := range status.Todos {
		response.Todos = append(response.Todos, &coagentv1.TodoItem{
			Content: item.Content, Status: item.Status, Priority: item.Priority,
		})
	}

	return response, nil
}

func contextUsage(usage *controllerapi.ContextUsageInfo) *coagentv1.ContextUsage {
	if usage == nil {
		return nil
	}

	result := &coagentv1.ContextUsage{
		UsedTokens:          int64(usage.Used),
		WindowTokens:        int64(usage.Window),
		Approximate:         usage.Approximate,
		Live:                usage.Live,
		OutputReserveTokens: int64(usage.OutputReserve),
		CompactionAtTokens:  int64(usage.CompactionAt),
	}

	for name, kind := range contextPartKinds {
		if tokens, ok := usage.Parts[name]; ok {
			part := &coagentv1.ContextPart{Kind: kind, Tokens: int64(tokens), Source: contextPartSource(usage, name)}
			if part.GetSource() == coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_REMEMBERED {
				part.RememberedAt = timestamppb.New(*usage.RememberedAt)
			}

			result.Parts = append(result.Parts, part)
		}
	}

	slices.SortFunc(
		result.Parts,
		func(a, b *coagentv1.ContextPart) int { return cmp.Compare(a.GetKind(), b.GetKind()) },
	)

	return result
}

func contextPartSource(usage *controllerapi.ContextUsageInfo, name string) coagentv1.ContextPartSource {
	switch {
	case usage.Live:
		return coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_LIVE
	case name == controllerapi.ContextPartRemainder:
		return coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_REMAINDER
	case (name == controllerapi.ContextPartSystemPrompt || name == controllerapi.ContextPartTools) &&
		usage.RememberedAt != nil:
		return coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_REMEMBERED
	default:
		return coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_STORED
	}
}

func oneShotBudget(info *controllerapi.BudgetInfo) *coagentv1.OneShotBudget {
	if info == nil {
		return nil
	}

	budget := &coagentv1.OneShotBudget{
		Generation: info.Generation, CostLimitUsd: info.CostLimitUSD, CostSpentUsd: info.CostSpentUSD,
		CostRemainingUsd: info.CostRemainingUSD, FiredReason: info.FiredReason,
		DurationLimitSeconds: seconds(info.DurationLimit), ElapsedSeconds: seconds(info.Elapsed),
		DurationRemainingSeconds: seconds(info.DurationRemaining),
	}

	switch info.State {
	case "armed":
		budget.State = coagentv1.BudgetState_BUDGET_STATE_ARMED
	case "fired":
		budget.State = coagentv1.BudgetState_BUDGET_STATE_FIRED
	case "released":
		budget.State = coagentv1.BudgetState_BUDGET_STATE_RELEASED
	}

	return budget
}

func seconds(value *time.Duration) *int64 {
	if value == nil {
		return nil
	}

	whole := int64(value.Seconds())

	return &whole
}

func (sessionService) ListInputs(
	ctx context.Context,
	req *coagentv1.ListInputsRequest,
) (*coagentv1.ListInputsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := pageLimit(req.GetLimit()); err != nil {
		return nil, err
	}

	if req.GetBeforeId() < 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "before_id must not be negative")
	}

	inputs, more, err := author.chat.SessionInputs(ctx, req.GetSessionId(), req.GetBeforeId(), int(req.GetLimit()))
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListInputsResponse{HasMore: more}
	for _, input := range inputs {
		response.Inputs = append(response.Inputs, sessionInput(input))
	}

	return response, nil
}

func sessionInput(input controllerapi.SessionInputInfo) *coagentv1.SessionInput {
	row := &coagentv1.SessionInput{
		Id: input.ID, SessionId: input.SessionID, Text: input.Text, SenderId: input.SenderID,
		SenderSessionId: input.SenderSessionID, SenderName: input.SenderName,
		Sender: inputSenders[input.Sender], State: inputStates[input.State],
	}
	if !input.ReceivedAt.IsZero() {
		row.ReceivedAt = timestamppb.New(input.ReceivedAt)
	}

	return row
}

var inputSenders = map[string]coagentv1.InputSender{
	controllerapi.InputSenderHuman:    coagentv1.InputSender_INPUT_SENDER_HUMAN,
	controllerapi.InputSenderApp:      coagentv1.InputSender_INPUT_SENDER_APP,
	controllerapi.InputSenderSession:  coagentv1.InputSender_INPUT_SENDER_SESSION,
	controllerapi.InputSenderSchedule: coagentv1.InputSender_INPUT_SENDER_SCHEDULE,
}

var inputStates = map[string]coagentv1.InputState{
	"pending":   coagentv1.InputState_INPUT_STATE_PENDING,
	"accepted":  coagentv1.InputState_INPUT_STATE_ACCEPTED,
	"handled":   coagentv1.InputState_INPUT_STATE_HANDLED,
	"rejected":  coagentv1.InputState_INPUT_STATE_REJECTED,
	"cancelled": coagentv1.InputState_INPUT_STATE_CANCELLED,
}

package localapi

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

// Values that a client sends and this server does not know become words that Validate refuses.
var (
	blockKinds = map[controllerapi.BlockKind]coagentv1.BlockKind{
		controllerapi.BlockKindAI:         coagentv1.BlockKind_BLOCK_KIND_AI,
		controllerapi.BlockKindBash:       coagentv1.BlockKind_BLOCK_KIND_BASH,
		controllerapi.BlockKindPython:     coagentv1.BlockKind_BLOCK_KIND_PYTHON,
		controllerapi.BlockKindJavaScript: coagentv1.BlockKind_BLOCK_KIND_JAVASCRIPT,
		controllerapi.BlockKindGroup:      coagentv1.BlockKind_BLOCK_KIND_GROUP,
	}
	listFormats = map[controllerapi.ListFormat]coagentv1.ListFormat{
		controllerapi.ListLines: coagentv1.ListFormat_LIST_FORMAT_LINES,
		controllerapi.ListJSON:  coagentv1.ListFormat_LIST_FORMAT_JSON,
	}
	connectionOutcomes = map[controllerapi.ConnectionOutcome]coagentv1.ConnectionOutcome{
		controllerapi.OnSuccess: coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_SUCCESS,
		controllerapi.OnFailure: coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_FAILURE,
		controllerapi.OnAlways:  coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_ALWAYS,
	}
	testOperators = map[controllerapi.TestOperator]coagentv1.TestOperator{
		controllerapi.TestIs:          coagentv1.TestOperator_TEST_OPERATOR_IS,
		controllerapi.TestIsNot:       coagentv1.TestOperator_TEST_OPERATOR_IS_NOT,
		controllerapi.TestContains:    coagentv1.TestOperator_TEST_OPERATOR_CONTAINS,
		controllerapi.TestContainsNot: coagentv1.TestOperator_TEST_OPERATOR_CONTAINS_NOT,
		controllerapi.TestGreater:     coagentv1.TestOperator_TEST_OPERATOR_GREATER,
		controllerapi.TestLess:        coagentv1.TestOperator_TEST_OPERATOR_LESS,
	}
	pipelineAuthors = map[string]coagentv1.PipelineAuthor{
		controllerapi.SavedByOperator: coagentv1.PipelineAuthor_PIPELINE_AUTHOR_OPERATOR,
		controllerapi.SavedByChat:     coagentv1.PipelineAuthor_PIPELINE_AUTHOR_PROJECT_CHAT,
	}
)

func pipelineRow(definition controllerapi.Pipeline) *coagentv1.Pipeline {
	result := &coagentv1.Pipeline{
		Id: definition.ID, WorkDir: definition.WorkDir, Name: definition.Name, Revision: definition.Revision,
		Image: definition.Image, SavedBy: pipelineAuthors[definition.SavedBy],
	}
	if !definition.UpdatedAt.IsZero() {
		result.UpdatedAt = timestamppb.New(definition.UpdatedAt)
	}

	if definition.Previous != nil {
		result.Previous = pipelineRow(*definition.Previous)
	}

	if last := definition.LastRun; last != nil {
		result.LastRun = &coagentv1.RunSummary{
			Id: last.ID, State: runStates[last.State],
			StartedAt: timestamppb.New(last.StartedAt), EndedAt: timestamp(last.EndedAt),
		}
	}

	for _, input := range definition.Inputs {
		result.Inputs = append(result.Inputs, &coagentv1.PipelineInput{
			Name: input.Name, Required: input.Required, Multiline: input.Multiline, Help: input.Help,
		})
	}

	for _, entry := range definition.Blocks {
		result.Blocks = append(result.Blocks, blockRow(entry))
	}

	for _, wanted := range definition.Schedules {
		result.Schedules = append(result.Schedules, &coagentv1.PipelineSchedule{
			Cron:      wanted.Cron,
			TimeZone:  wanted.TimeZone,
			Inputs:    wanted.Inputs,
			Paused:    wanted.Paused,
			NextAt:    timestamp(wanted.NextAt),
			LastRunId: wanted.LastRunID,
			Note:      wanted.Note,
		})
	}

	for _, connection := range definition.Connections {
		result.Connections = append(result.Connections, connectionRow(connection))
	}

	return result
}

func blockRow(entry controllerapi.Block) *coagentv1.Block {
	result := &coagentv1.Block{
		Name: entry.Name, Kind: blockKinds[entry.Kind], Script: entry.Script,
		RunningModel: entry.RunningModel, RunningEffort: entry.RunningEffort,
	}
	if entry.Position != nil {
		result.Position = &coagentv1.Position{X: entry.Position.X, Y: entry.Position.Y}
	}

	if entry.AI != nil {
		result.Ai = &coagentv1.AISettings{
			Model: entry.AI.Model, Effort: entry.AI.Effort,
			Instructions: entry.AI.Instructions, Message: entry.AI.Message,
		}
	}

	if entry.Group != nil {
		result.Group = groupRow(*entry.Group)
	}

	return result
}

func groupRow(settings controllerapi.GroupSettings) *coagentv1.GroupSettings {
	result := &coagentv1.GroupSettings{}
	if each := settings.ForEach; each != nil {
		result.ForEach = &coagentv1.ForEach{List: each.List, Format: listFormats[each.Format], GoOn: each.GoOn}
	}

	for _, entry := range settings.Blocks {
		result.Blocks = append(result.Blocks, blockRow(entry))
	}

	for _, connection := range settings.Connections {
		result.Connections = append(result.Connections, connectionRow(connection))
	}

	return result
}

func connectionRow(connection controllerapi.Connection) *coagentv1.Connection {
	result := &coagentv1.Connection{
		From: connection.From, To: connection.To, On: connectionOutcomes[connection.On],
		Limit: int32(connection.Limit),
	}
	if test := connection.Test; test != nil {
		result.Test = &coagentv1.ConnectionTest{
			Value: test.Value, Operator: testOperators[test.Operator], Against: test.Against,
		}
	}

	return result
}

// sentPipeline reads what a client may set; the server's own fields are left out.
func sentPipeline(sent *coagentv1.Pipeline) controllerapi.Pipeline {
	result := controllerapi.Pipeline{
		Name: sent.GetName(), ID: sent.GetId(), Revision: sent.GetRevision(),
		Image:     sent.GetImage(),
		Inputs:    []controllerapi.PipelineInput{},
		Schedules: []controllerapi.PipelineSchedule{},
		Blocks:    []controllerapi.Block{}, Connections: []controllerapi.Connection{},
	}

	for _, input := range sent.GetInputs() {
		result.Inputs = append(result.Inputs, controllerapi.PipelineInput{
			Name:      input.GetName(),
			Required:  input.GetRequired(),
			Multiline: input.GetMultiline(),
			Help:      input.GetHelp(),
		})
	}

	for _, entry := range sent.GetBlocks() {
		result.Blocks = append(result.Blocks, sentBlock(entry))
	}

	for _, wanted := range sent.GetSchedules() {
		result.Schedules = append(result.Schedules, controllerapi.PipelineSchedule{
			Cron:     wanted.GetCron(),
			TimeZone: wanted.GetTimeZone(),
			Inputs:   wanted.GetInputs(),
			Paused:   wanted.GetPaused(),
		})
	}

	for _, connection := range sent.GetConnections() {
		result.Connections = append(result.Connections, sentConnection(connection))
	}

	return result
}

func sentBlock(entry *coagentv1.Block) controllerapi.Block {
	result := controllerapi.Block{
		Name: entry.GetName(), Kind: word(blockKinds, entry.GetKind()), Script: entry.GetScript(),
	}
	if position := entry.GetPosition(); position != nil {
		result.Position = &controllerapi.BlockPosition{X: position.GetX(), Y: position.GetY()}
	}

	if settings := entry.GetAi(); settings != nil {
		result.AI = &controllerapi.AISettings{
			Model: settings.GetModel(), Effort: settings.GetEffort(),
			Instructions: settings.GetInstructions(), Message: settings.GetMessage(),
		}
	}

	if settings := entry.GetGroup(); settings != nil {
		result.Group = sentGroup(settings)
	}

	return result
}

func sentGroup(settings *coagentv1.GroupSettings) *controllerapi.GroupSettings {
	result := &controllerapi.GroupSettings{Blocks: []controllerapi.Block{}, Connections: []controllerapi.Connection{}}
	if each := settings.GetForEach(); each != nil {
		result.ForEach = &controllerapi.ForEach{
			List:   each.GetList(),
			Format: controllerapi.ListLines,
			GoOn:   each.GetGoOn(),
		}
		if each.GetFormat() != coagentv1.ListFormat_LIST_FORMAT_UNSPECIFIED {
			result.ForEach.Format = word(listFormats, each.GetFormat())
		}
	}

	for _, entry := range settings.GetBlocks() {
		result.Blocks = append(result.Blocks, sentBlock(entry))
	}

	for _, connection := range settings.GetConnections() {
		result.Connections = append(result.Connections, sentConnection(connection))
	}

	return result
}

func sentConnection(connection *coagentv1.Connection) controllerapi.Connection {
	result := controllerapi.Connection{
		From:  connection.GetFrom(),
		To:    connection.GetTo(),
		On:    controllerapi.OnSuccess,
		Limit: int(connection.GetLimit()),
	}
	if connection.GetOn() != coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_UNSPECIFIED {
		result.On = word(connectionOutcomes, connection.GetOn())
	}

	if test := connection.GetTest(); test != nil {
		result.Test = &controllerapi.ConnectionTest{
			Value: test.GetValue(), Operator: word(testOperators, test.GetOperator()), Against: test.GetAgainst(),
		}
	}

	return result
}

func word[K ~string, V interface {
	comparable
	String() string
}](words map[K]V, value V) K {
	for name, known := range words {
		if known == value {
			return name
		}
	}

	return K(value.String())
}

func timestamp(at *time.Time) *timestamppb.Timestamp {
	if at == nil {
		return nil
	}

	return timestamppb.New(*at)
}

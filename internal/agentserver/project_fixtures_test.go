package agentserver

import (
	"context"

	"github.com/pilat/coagent/internal/projectchat"
)

type protocolProjectCall struct {
	method, name, state, text string
	caller, target            int64
	save                      projectchat.Save
	inputs                    map[string]string
}

func (o *protocolToolOwner) ListPipelines(_ context.Context, caller int64) (string, error) {
	return o.answerProject(protocolProjectCall{method: "ListPipelines", caller: caller})
}

func (o *protocolToolOwner) ReadPipeline(_ context.Context, caller int64, name string) (string, error) {
	return o.answerProject(protocolProjectCall{method: "ReadPipeline", caller: caller, name: name})
}

func (o *protocolToolOwner) SavePipeline(_ context.Context, caller int64, save projectchat.Save) (string, error) {
	return o.answerProject(protocolProjectCall{method: "SavePipeline", caller: caller, save: save})
}

func (o *protocolToolOwner) ListRuns(_ context.Context, caller int64, name, state string) (string, error) {
	return o.answerProject(protocolProjectCall{method: "ListRuns", caller: caller, name: name, state: state})
}

func (o *protocolToolOwner) ReadRun(_ context.Context, caller, run int64, block string, _ int) (string, error) {
	return o.answerProject(protocolProjectCall{method: "ReadRun", caller: caller, target: run, name: block})
}

func (o *protocolToolOwner) StartRun(
	_ context.Context, caller int64, name string, inputs map[string]string,
) (string, error) {
	return o.answerProject(protocolProjectCall{method: "StartRun", caller: caller, name: name, inputs: inputs})
}

func (o *protocolToolOwner) StopRun(_ context.Context, caller, run int64) (string, error) {
	return o.answerProject(protocolProjectCall{method: "StopRun", caller: caller, target: run})
}

func (o *protocolToolOwner) SendToBlock(_ context.Context, caller, target int64, message string) (string, error) {
	return o.answerProject(protocolProjectCall{method: "SendToBlock", caller: caller, target: target, text: message})
}

func (o *protocolToolOwner) answerProject(call protocolProjectCall) (string, error) {
	o.record(protocolToolCall{method: call.method, caller: call.caller, project: call})

	return o.text, o.err
}

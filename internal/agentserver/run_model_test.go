package agentserver

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/version"
)

type runReference struct {
	open    bool
	active  bool
	started bool
	live    bool
}

type runModelDriver struct {
	t         *testing.T
	server    *Server
	transport connect.Transport
	token     string
	client    agentv1connect.AgentServiceClient
	stream    agentv1connect.AgentServiceAttachClientStream
	run       *Run
	model     runReference
	trace     []string
}

func TestHarnessModel_AnActivatedRunReportsOnce(t *testing.T) {
	for name, trace := range map[string][]string{
		"one start and end": {"open", "activate", "start", "start", "end", "end", "start"},
		"skip":              {"open", "activate", "end", "end"},
		"switch":            {"open", "activate", "switch", "start", "switch", "end"},
		"stop":              {"open", "activate", "start", "stop", "end"},
		"retire then rearm": {"open", "activate", "retire", "end", "open", "activate", "start", "end"},
		"replacement":       {"open", "activate", "start", "open", "activate", "start", "end"},
		"token ends":        {"open", "activate", "end token", "start", "end", "switch"},
		"new token":         {"open", "activate", "end", "end token", "open", "activate", "end"},
	} {
		t.Run(name, func(t *testing.T) { runModelTrace(t, trace) })
	}

	var walk func([]string, int)
	walk = func(trace []string, left int) {
		if left == 0 {
			runModelTrace(t, trace)
			return
		}
		for _, command := range []string{"open", "activate", "start", "end", "stop", "switch", "end token"} {
			walk(append(trace, command), left-1)
		}
	}
	for length := range 5 {
		walk(nil, length)
	}
}

func runModelTrace(t *testing.T, trace []string) {
	t.Helper()
	server := New(
		&protocolStore{},
		eventFunc(func(int64, sessionevent.Notification) {}),
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)
	transport, closeTransport := serveTestSocket(t, server)
	defer closeTransport()
	driver := runModelDriver{
		t:         t,
		server:    server,
		transport: transport,
		trace:     trace,
	}
	driver.connect()
	defer driver.stream.Close()
	defer func() {
		endRun(server, 1)
		server.End(driver.token, ErrAgentEnded)
	}()
	for _, command := range trace {
		driver.apply(command)
		client := agentclient.New(driver.transport, driver.token)
		_, err := client.Model(1).Chat(t.Context(), llmwire.Request{Model: "m"})
		if driver.model.live && driver.model.open {
			require.NoError(t, err, trace)
		} else {
			require.Error(t, err, trace)
		}
	}
}

func (d *runModelDriver) connect() {
	d.token = openTestTree(d.t, d.server, 1)
	d.client = agentv1connect.NewAgentServiceClient(bearerClient(d.transport, d.token))
	stream, err := d.client.Attach(d.t.Context(), &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(d.t, err, d.trace)
	receiveTestTree(d.t, stream)
	d.stream = stream
	d.model.live = true
}

func (d *runModelDriver) apply(command string) {
	d.t.Helper()
	switch command {
	case "open":
		if !d.model.live {
			require.NoError(d.t, d.stream.Close())
			d.connect()
		}
		d.server.OpenRun(1, grantModelChoice("m"))
		d.model.open = true
		d.model.active = false
		d.model.started = false
	case "activate":
		if d.model.open && !d.model.active && d.model.live {
			d.run = d.server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
			message, err := d.stream.Receive()
			require.NoError(d.t, err, d.trace)
			require.NotNil(d.t, message.GetActivate(), d.trace)
			d.model.active = true
		}
	case "start":
		allowed := d.model.live && d.model.active && !d.model.started
		_, err := d.client.ReportRunStart(d.t.Context(), &agentv1.ReportRunStartRequest{SessionId: 1})
		d.allowed(err, allowed)
		if allowed {
			d.model.started = true
		}
	case "end":
		d.end()
	case "stop":
		d.stop()
	case "switch":
		d.switchModel()
	case "retire":
		d.retire()
	case "end token":
		d.server.End(d.token, ErrAgentEnded)
		d.model.live = false
		if d.model.active {
			d.model.open = false
			d.model.active = false
		}
	}
}

func (d *runModelDriver) retire() {
	d.t.Helper()
	answer := d.server.RetireSession(1, 1)
	message, err := d.stream.Receive()
	require.NoError(d.t, err, d.trace)
	require.NotNil(d.t, message.GetRetireSession(), d.trace)
	_, err = d.client.Answer(d.t.Context(), &agentv1.AnswerRequest{RequestId: message.GetRequestId()})
	require.NoError(d.t, err, d.trace)
	require.NoError(d.t, <-answer, d.trace)
}

func (d *runModelDriver) end() {
	allowed := d.model.live && d.model.active
	_, err := d.client.ReportRunEnd(d.t.Context(), &agentv1.ReportRunEndRequest{SessionId: 1})
	d.allowed(err, allowed)
	if allowed {
		_, waitErr := d.run.Wait(d.t.Context())
		require.NoError(d.t, waitErr, d.trace)
		d.model.open = false
		d.model.active = false
	}
}

func (d *runModelDriver) stop() {
	if !d.model.live || !d.model.active {
		return
	}
	ctx, cancel := context.WithCancel(d.t.Context())
	cancel()
	ended := make(chan sessionwire.RunEnd, 1)
	go func() {
		report, waitErr := d.run.Wait(ctx)
		require.NoError(d.t, waitErr, d.trace)
		ended <- report
	}()
	message, err := d.stream.Receive()
	require.NoError(d.t, err, d.trace)
	require.NotNil(d.t, message.GetStop(), d.trace)
	_, err = d.client.ReportRunEnd(d.t.Context(), &agentv1.ReportRunEndRequest{SessionId: 1})
	require.NoError(d.t, err, d.trace)
	<-ended
	d.model.open = false
	d.model.active = false
}

func (d *runModelDriver) switchModel() {
	if d.model.open && !d.model.active {
		if !d.model.live {
			return
		}
		d.apply("activate")
	}

	model := &protocolModel{response: &llmwire.Response{}}
	answer := d.server.SwitchModel(1, ModelChoice{Model: "m", Client: model})
	if !d.model.open {
		require.Nil(d.t, answer, d.trace)
		require.Equal(d.t, 1, model.closed, d.trace)
		return
	}
	require.NotNil(d.t, answer, d.trace)
	if d.model.active && d.model.live {
		message, err := d.stream.Receive()
		require.NoError(d.t, err, d.trace)
		require.NotNil(d.t, message.GetSetModel(), d.trace)
		_, err = d.client.Answer(d.t.Context(), &agentv1.AnswerRequest{RequestId: message.GetRequestId()})
		require.NoError(d.t, err, d.trace)
	}
	require.NoError(d.t, <-answer, d.trace)
}

func (d *runModelDriver) allowed(err error, allowed bool) {
	d.t.Helper()
	if allowed {
		require.NoError(d.t, err, d.trace)
		return
	}
	code := connect.CodePermissionDenied
	if !d.model.live {
		code = connect.CodeUnauthenticated
	}
	require.Equal(d.t, code, connect.CodeOf(err), d.trace)
}

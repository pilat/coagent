package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/tool"
)

type bashWaitGuardStub struct {
	err   error
	calls int
}

func (g *bashWaitGuardStub) RefuseWait(context.Context) error {
	g.calls++

	return g.err
}

func TestStartsWithLongWait(t *testing.T) {
	tests := []struct {
		command string
		long    bool
	}{
		{command: "sleep 240; ls node_modules | wc -l", long: true},
		{command: "sleep 120; tail -5 /tmp/bgp_X.output 2>/dev/null | sed 's/x/y/'; date -u +%T", long: true},
		{command: "sleep 11", long: true},
		{command: "sleep\t240", long: true},
		{command: "  sleep 240", long: true},
		{command: "sleep 240;", long: true},
		{command: "sleep 15 && cat out", long: true},
		{command: "sleep 240\nls", long: true},
		{command: "sleep 60s; ls", long: true},
		{command: "sleep 2m; ls", long: true},
		{command: "sleep 1h", long: true},
		{command: ""},
		{command: "sleep"},
		{command: "sleep\n240; printf up"},
		{command: "sleep 5"},
		{command: "sleep 10"},
		{command: "sleep 10; ls"},
		{command: "sleep 5; curl localhost:3000"},
		{command: "sleep 10s && ls"},
		{command: "sleep 240 & npm test"},
		{command: "echo sleep 240"},
		{command: "ls; sleep 240"},
		{command: "cd web && sleep 240; ls"},
		{command: "sleepy 240"},
		{command: "until curl localhost:3000; do sleep 60; done"},
		{command: "sleep 999999999999999999999h"},
		{command: "timeout 300 sleep 240"},
		{command: "sleep 1m 30s"},
		{command: "sleep 10.5"},
		{command: "sleep $N"},
		{command: "sleep infinity"},
		{command: "sleep 240 | cat"},
		{command: "sleep 240 2>/dev/null; ls"},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.long, startsWithLongWait(tt.command))
		})
	}
}

func TestBashTool_LongLeadingWaitAsksTheWaitGuard(t *testing.T) {
	refused := errors.New("background completion pending")
	runnerErr := errors.New("sandbox unavailable")
	const probe = "sleep 240; ls node_modules | wc -l; tail /tmp/bgp_X.output"
	tests := []struct {
		name       string
		params     bashParams
		guard      WaitGuard
		runnerErr  error
		wantError  bool
		guardCalls int
	}{
		{
			name: "captured output probe",
			params: bashParams{
				Command: "sleep 120; tail -5 /tmp/bgp_X.output 2>/dev/null | sed 's/x/y/'; date -u +%T",
			},
			guard:      &bashWaitGuardStub{err: refused},
			wantError:  true,
			guardCalls: 1,
		},
		{
			name:       "other probe",
			params:     bashParams{Command: probe},
			guard:      &bashWaitGuardStub{err: refused},
			wantError:  true,
			guardCalls: 1,
		},
		{
			name:   "short leading sleep",
			params: bashParams{Command: "sleep 0; printf up"},
			guard:  &bashWaitGuardStub{err: refused},
		},
		{
			name: "explicit background",
			params: bashParams{
				Command:    probe,
				Background: true,
			},
			guard: &bashWaitGuardStub{err: refused},
		},
		{
			name: "deadline below in-turn limit",
			params: bashParams{
				Command: probe,
				Timeout: 100,
			},
			guard: &bashWaitGuardStub{err: refused},
		},
		{
			name: "deadline at in-turn limit",
			params: bashParams{
				Command: probe,
				Timeout: 10000,
			},
			guard:      &bashWaitGuardStub{err: refused},
			wantError:  true,
			guardCalls: 1,
		},
		{
			name:       "nothing pending",
			params:     bashParams{Command: probe},
			guard:      &bashWaitGuardStub{},
			runnerErr:  runnerErr,
			guardCalls: 1,
		},
		{
			name:      "no guard",
			params:    bashParams{Command: probe},
			runnerErr: runnerErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, sessionID := newTestProcessService(t)
			runner := &bashRunnerStub{err: tt.runnerErr}
			bash := newBashToolWithAccess(
				t.TempDir(),
				runner,
				service,
				"project-1",
				sessionID,
				sessionID,
				nil,
				tt.guard,
			)
			params, err := json.Marshal(tt.params)
			require.NoError(t, err)
			result, err := bash.Execute(tool.WithCallID(t.Context(), "wait-probe"), params)
			if guard, ok := tt.guard.(*bashWaitGuardStub); ok {
				assert.Equal(t, tt.guardCalls, guard.calls)
			}
			if tt.wantError {
				require.ErrorIs(t, err, refused)
				require.EqualError(t, err, "this command starts with a long wait: "+refused.Error())
				assert.Nil(t, result)
				assert.Empty(t, runner.command, "refusal must precede shell construction")

				return
			}

			if tt.runnerErr != nil {
				require.ErrorIs(t, err, tt.runnerErr)
				assert.Nil(t, result)
				assert.Equal(t, tt.params.Command, runner.command)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Equal(t, tt.params.Command, runner.command)
		})
	}
}

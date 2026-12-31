package environment

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestCommand_Refusals(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		command Command
		want    string
	}{
		"other program": {command: Command{Program: "sh"}, want: `program "sh" is not one of bash, node, python3`},
		"no program":    {command: Command{}, want: `program "" is not one of`},
		"script":        {command: Command{Program: "bash", Script: "true\x00"}, want: "the script holds a NUL byte"},
		"empty name": {
			command: Command{Program: "bash", Environment: map[string]string{"": "x"}},
			want:    `"" is not the name of an environment variable`,
		},
		"assignment as a name": {
			command: Command{Program: "bash", Environment: map[string]string{"A=B": "x"}},
			want:    `"A=B" is not the name of an environment variable`,
		},
		"value": {
			command: Command{Program: "bash", Environment: map[string]string{"COAGENT_INPUT": "a\x00b"}},
			want:    "variable COAGENT_INPUT holds a NUL byte",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.ErrorContains(t, tc.command.check(), tc.want)
		})
	}
}

func TestCommand_ReplacesNothingTheServerSets(t *testing.T) {
	t.Parallel()
	for _, name := range append([]string{treeMark, "GIT_CONFIG_KEY_7", "LD_PRELOAD", "LD_LIBRARY_PATH", "BASH_ENV", "ENV", "BASH_FUNC_x%%"}, config.BoxEnvironment...) {
		command := Command{Program: "bash", Environment: map[string]string{name: "other"}}
		require.EqualError(t, command.check(), "variable "+name+" is reserved for the box")
	}
}

func TestReadCommandInput_Refusals(t *testing.T) {
	t.Parallel()
	encode := func(input CommandInput) string {
		data, err := json.Marshal(input)
		require.NoError(t, err)
		return string(data)
	}
	token := strings.Repeat("t", commandTokenLength)
	for name, tc := range map[string]struct{ input, want string }{
		"nothing":       {input: "", want: "decode the command"},
		"two documents": {input: strings.Repeat(encode(CommandInput{Token: token}), 2), want: "decode the command"},
		"short token":   {input: encode(CommandInput{Token: "short"}), want: "command mode requires one tree token"},
		"program":       {input: encode(CommandInput{Token: token, Program: "/bin/sh"}), want: "is not one of"},
		"too large":     {input: strings.Repeat(" ", maxCommandInput+1), want: "too large"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := ReadCommandInput(strings.NewReader(tc.input))
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestCommandOutput_RemovesTheEndingAtAnyCut(t *testing.T) {
	t.Parallel()
	const ending = AgentReady + "ENDING"
	for _, output := range []string{"", "text", "\x00", "\x00END", "\x00ENDING twice", "\x00\x00"} {
		for size := 1; size <= len(output)+len(ending)+3; size++ {
			var passed bytes.Buffer
			filter := &commandOutput{next: &passed, ending: ending}
			for data := []byte(output + ending + "007"); len(data) != 0; data = data[min(size, len(data)):] {
				count, err := filter.Write(data[:min(size, len(data))])
				require.NoError(t, err)
				require.Equal(t, min(size, len(data)), count)
			}
			require.True(t, filter.ended(), "%q in writes of %d", output, size)
			assert.Equal(t, 7, filter.status())
			assert.Equal(t, output, passed.String())
		}
	}
}

func TestCommandOutput_WithoutTheEndingLosesNothing(t *testing.T) {
	t.Parallel()
	var passed bytes.Buffer
	filter := &commandOutput{next: &passed, ending: AgentReady + "ENDING"}
	_, err := filter.Write([]byte("live"))
	require.NoError(t, err)
	assert.Equal(t, "live", passed.String(), "ordinary output must not wait")
	_, err = filter.Write([]byte("\x00END"))
	require.NoError(t, err)
	assert.False(t, filter.ended())
	require.NoError(t, filter.flush())
	assert.Equal(t, "live\x00END", passed.String())
}

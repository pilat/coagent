package logger

import (
	"io"
	"slices"

	"go.uber.org/zap/zapcore"
)

// MaxRelayLineBytes bounds one agent log payload after masking.
const MaxRelayLineBytes = 64 * 1024

var relayCore zapcore.Core

// Relay masks before clipping and preserves the agent's existing console prefix.
func Relay(source, line string, secrets ...string) string {
	values := append([]string(nil), loadRedactedValues()...)

	for _, value := range secrets {
		if value != "" {
			values = append(values, value)
		}
	}

	slices.SortFunc(values, func(a, b string) int { return len(b) - len(a) })

	lookahead := max(0, len(line)-MaxRelayLineBytes)
	line = redact(line, values)
	line = line[:min(max(0, len(line)-lookahead), MaxRelayLineBytes)]
	_ = relayCore.Write(zapcore.Entry{Message: source + " | " + line}, nil)

	return line
}

// RelayBufferSize leaves enough lookahead to mask a value crossing the cutoff.
func RelayBufferSize(secrets ...string) int {
	longest := 0
	for _, value := range loadRedactedValues() {
		longest = max(longest, len(value))
	}

	for _, value := range secrets {
		longest = max(longest, len(value))
	}

	return MaxRelayLineBytes + longest
}

func newRelayCore(w io.Writer) zapcore.Core {
	encoder := zapcore.NewConsoleEncoder(zapcore.EncoderConfig{MessageKey: "message"})
	return newRedactingCore(zapcore.NewCore(encoder, zapcore.AddSync(w), atom))
}

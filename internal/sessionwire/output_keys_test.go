package sessionwire

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoopOutputKey_MatchesEveryConstructor(t *testing.T) {
	for _, test := range []struct {
		key  string
		want string
	}{
		{key: "", want: ""},
		{key: CompactionKey(7), want: "compaction:7:succeeded"},
		{key: EmptyStopKey(7), want: "empty:7:terminal"},
		{key: IntegrityErrorKey(7), want: "integrity:7:error"},
		{key: ProjectionErrorKey(7), want: "projection-error:7:terminal"},
		{key: RunErrorKey(3, 7), want: "run:3:7:error"},
		{key: InputCompactionKey(7, CompactionDeferred), want: "input:7:compact:deferred"},
		{key: InputCompactionKey(7, CompactionStarted), want: "input:7:compact:started"},
		{key: InputCompactionKey(7, CompactionSucceeded), want: "input:7:compact:succeeded"},
		{key: InputCompactionKey(7, CompactionParked), want: "input:7:compact:parked"},
		{key: InputCompactionKey(7, CompactionNothing), want: "input:7:compact:nothing"},
		{key: InputCompactionKey(7, CompactionFailed), want: "input:7:compact:failed"},
	} {
		t.Run(test.want, func(t *testing.T) {
			assert.Equal(t, test.want, test.key)
			assert.True(t, LoopOutputKey(test.key))
		})
	}
}

func TestLoopOutputKey_RefusesEveryHostKey(t *testing.T) {
	assert.Equal(t, "input:7:activation:applied", ActivationAppliedKey(7))
	for _, key := range []string{
		"input:7:sent",
		"input:7:signal",
		"input:7:rejected",
		"input:7:skill_receipt",
		ActivationAppliedKey(7),
		"input:7:activation:expired",
		"input:7:help:result",
		"input:7:status:result",
		"input:7:schedules:result",
		"schedule:7:announcement",
		"tool:call:direct:0",
		"message:7:reply",
		"session:7:opened",
		InputCompactionKey(7, "signal"),
		InputCompactionKey(7, "sent"),
		InputCompactionKey(7, "unknown"),
		"input::compact:started",
		"run:ordinary",
		"run:3::error",
		"compaction:7:unknown",
		"empty:7:error",
		"integrity:7:terminal",
		"projection-error:7:error",
	} {
		t.Run(key, func(t *testing.T) {
			assert.False(t, LoopOutputKey(key))
		})
	}
}

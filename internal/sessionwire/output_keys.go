package sessionwire

import (
	"fmt"
	"strings"
)

const (
	inputKeyPrefix           = "input"
	compactionKeyPrefix      = "compaction"
	emptyKeyPrefix           = "empty"
	integrityKeyPrefix       = "integrity"
	projectionErrorKeyPrefix = "projection-error"
	runKeyPrefix             = "run"
	compactKeyPart           = "compact"
	errorKeyPhase            = "error"
	terminalKeyPhase         = "terminal"
	stepKeyFormat            = "%s:%d:%s"
)

const (
	// CompactionDeferred preserves the first notice while a command waits.
	CompactionDeferred = "deferred"
	// CompactionStarted identifies a command's progress notice.
	CompactionStarted = "started"
	// CompactionSucceeded identifies the committed checkpoint's notice.
	CompactionSucceeded = "succeeded"
	// CompactionParked settles a command stopped by its budget.
	CompactionParked = "parked"
	// CompactionNothing settles a command with no candidate to summarize.
	CompactionNothing = "nothing"
	// CompactionFailed settles a command without replacing its transcript.
	CompactionFailed = "failed"
)

// InputCompactionKey keeps all notices of one command under its input.
func InputCompactionKey(inputID int64, phase string) string {
	return fmt.Sprintf("%s:%d:%s:%s", inputKeyPrefix, inputID, compactKeyPart, phase)
}

// CompactionKey identifies an automatic checkpoint by its stored summary.
func CompactionKey(messageID int64) string {
	return fmt.Sprintf(stepKeyFormat, compactionKeyPrefix, messageID, CompactionSucceeded)
}

// EmptyStopKey deduplicates a terminal empty response at its iteration.
func EmptyStopKey(iteration int) string {
	return fmt.Sprintf(stepKeyFormat, emptyKeyPrefix, iteration, terminalKeyPhase)
}

// IntegrityErrorKey deduplicates a rejected model response at its iteration.
func IntegrityErrorKey(iteration int) string {
	return fmt.Sprintf(stepKeyFormat, integrityKeyPrefix, iteration, errorKeyPhase)
}

// ProjectionErrorKey deduplicates a failed projection at its iteration.
func ProjectionErrorKey(iteration int) string {
	return fmt.Sprintf(stepKeyFormat, projectionErrorKeyPrefix, iteration, terminalKeyPhase)
}

// RunErrorKey lets fresh model-bound input produce its own run error notice.
func RunErrorKey(generation int64, iteration int) string {
	return fmt.Sprintf("%s:%d:%d:%s", runKeyPrefix, generation, iteration, errorKeyPhase)
}

// ActivationAppliedKey reserves the receipt for the input whose grant was spent.
func ActivationAppliedKey(inputID int64) string {
	return fmt.Sprintf("%s:%d:activation:applied", inputKeyPrefix, inputID)
}

// LoopOutputKey excludes keys reserved for host-authored rows.
func LoopOutputKey(key string) bool {
	if key == "" {
		return true
	}

	parts := strings.Split(key, ":")
	if len(parts) < 3 || parts[1] == "" {
		return false
	}

	switch parts[0] {
	case compactionKeyPrefix:
		return len(parts) == 3 && parts[2] == CompactionSucceeded
	case emptyKeyPrefix, projectionErrorKeyPrefix:
		return len(parts) == 3 && parts[2] == terminalKeyPhase
	case integrityKeyPrefix:
		return len(parts) == 3 && parts[2] == errorKeyPhase
	case runKeyPrefix:
		return len(parts) == 4 && parts[2] != "" && parts[3] == errorKeyPhase
	case inputKeyPrefix:
		if len(parts) != 4 || parts[2] != compactKeyPart {
			return false
		}

		switch parts[3] {
		case CompactionDeferred,
			CompactionStarted,
			CompactionSucceeded,
			CompactionParked,
			CompactionNothing,
			CompactionFailed:
			return true
		}
	}

	return false
}

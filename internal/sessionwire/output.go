package sessionwire

import "fmt"

const (
	OutputPhaseReply = "reply"
	OutputPhaseFinal = "final"

	OutputMessage         OutputType = "message"
	OutputSessionOpened   OutputType = "session_opened"
	OutputSessionReplaced OutputType = "session_replaced"
	OutputSessionClosed   OutputType = "session_closed"
)

const (
	OutputAttributeFile   = "file"
	OutputAttributeSource = "source"
)

const (
	// Caps one tool-result row's direct output; batch aggregation must fit
	// the same budget because the combined result is a single row.
	MaxDirectMessages     = 4
	MaxDirectMessageBytes = 16 * 1024
	MaxDirectTotalBytes   = 32 * 1024
)

const (
	OutputLengthRecoveryPrompt  = "[AUTOMATED RECOVERY: The previous model response reached its output limit and was discarded. Repeat the current step as a complete, concise response. If tools are needed, split the work into smaller calls.]"
	OutputLengthTerminalError   = "Model response reached the output limit twice."
	UnknownFinishTerminalError  = "Model response ended with an unknown finish reason."
	RejectedReasonOutputLength  = "output_length"
	RejectedReasonUnknownFinish = "unknown_finish"
)

const integrityErrorPrefix = "❌ LLM error: "

type OutputType string

type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// SkillReceiptText keeps command and tool skill receipts identical.
func SkillReceiptText(name string) string {
	return "🔧 Activated skill: " + name
}

// CommandTurnRefusalText keeps early tool and authoritative server refusals identical.
func CommandTurnRefusalText(command string) string {
	return "This change requires a current user message beginning with " + command + "."
}

func IntegrityErrorNotice(errorText string) string {
	return integrityErrorPrefix + errorText
}

// EmptyStopTerminalNotice also serves as a child's recovered result so recovery
// does not fabricate a model-authored answer.
func EmptyStopTerminalNotice(count int) string {
	return fmt.Sprintf(
		"⚠️ Model returned %d consecutive empty responses. Session paused — waiting for input.",
		count,
	)
}

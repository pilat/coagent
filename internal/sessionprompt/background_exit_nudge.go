package sessionprompt

import "strings"

// RenderBackgroundExitNudge tells a subagent that stopping now does not deliver its result.
func RenderBackgroundExitNudge(processes string) string {
	var sb strings.Builder

	sb.WriteString("You ended your response while background processes you started are still running:\n")

	sb.WriteString(processes)

	sb.WriteString(
		"\nIf you are waiting for a result: reply with one word and stop. Nothing is sent to your parent yet;" +
			" you are resumed when the process completes, and your answer after that is the one your parent receives." +
			"\nIf you no longer need a result: cancel the process with cancel_process, then give your final answer." +
			"\nThat final answer is all your parent receives, and it replaces everything you said before:" +
			" write it as the complete result with every finding and caveat, not only what changed since.",
	)

	return sb.String()
}

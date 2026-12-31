package sessionprompt

// BuildBlockSection labels a block's instructions as the instruction files before it are labelled.
func BuildBlockSection(instructions string) string {
	if instructions == "" {
		return ""
	}

	return "\n\n[block] Set by the operator for this block of the project's pipeline\n\n" + instructions
}

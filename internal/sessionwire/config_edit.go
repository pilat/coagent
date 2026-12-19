package sessionwire

// ConfigEdit distinguishes a refused document from a failed call.
type ConfigEdit struct {
	Summary string
	Refusal string
}

// ConfigDocumentRequiredText keeps direct calls and tool validation identical.
func ConfigDocumentRequiredText() string {
	return "document is required"
}

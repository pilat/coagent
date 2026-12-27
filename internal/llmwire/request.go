package llmwire

// Request keeps the model choice and the complete input of one call together.
type Request struct {
	Model    string       `json:"model"`
	Effort   string       `json:"effort"`
	System   string       `json:"system"`
	Messages []Message    `json:"messages"`
	Tools    []ToolSchema `json:"tools"`
	Options  ChatOptions  `json:"options"`
}

// ImageSlots defines the order of the image bytes beside the JSON payload.
func (r *Request) ImageSlots() []*ImageRef {
	var slots []*ImageRef

	for i := range r.Messages {
		for j := range r.Messages[i].Images {
			slots = append(slots, &r.Messages[i].Images[j])
		}
	}

	return slots
}

package configapply

import (
	"slices"

	"github.com/pilat/coagent/internal/config"
)

func (a *Service) exposesRestoredValue(document, restored string) bool {
	// Staging already validated this candidate.
	candidate, _ := config.ParseUnifiedConfig([]byte(restored))
	registered := append(slices.Clone(a.secrets), config.SecretValues(nil, candidate)...)

	submittedHidden, _ := a.hideWith(document, registered)
	restoredHidden, _ := a.hideWith(restored, registered)
	submittedVisible := placeholderPattern.ReplaceAllString(submittedHidden, "")
	restoredVisible := placeholderPattern.ReplaceAllString(restoredHidden, "")

	return submittedVisible != restoredVisible
}

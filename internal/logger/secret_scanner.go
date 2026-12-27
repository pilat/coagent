package logger

import "bytes"

// SecretScanner detects registered values across arbitrary consecutive byte parts.
type SecretScanner struct {
	values  []string
	tail    []byte
	overlap int
	found   bool
}

// NewSecretScanner snapshots the registry for one file's complete check.
func NewSecretScanner() *SecretScanner {
	values := loadRedactedValues()
	overlap := 0

	for _, value := range values {
		overlap = max(overlap, len(value)-1)
	}

	return &SecretScanner{
		values:  values,
		overlap: overlap,
	}
}

// Write retains only the suffix needed to recognize a split registered value.
func (s *SecretScanner) Write(part []byte) {
	if s.found || len(s.values) == 0 {
		return
	}

	s.tail = append(s.tail, part...)
	content := s.tail

	for _, value := range s.values {
		if bytes.Contains(content, []byte(value)) {
			s.found = true
			s.tail = nil

			return
		}
	}

	keep := min(s.overlap, len(content))
	s.tail = content[len(content)-keep:]
}

// Found reports whether any part contained a registered value, including across boundaries.
func (s *SecretScanner) Found() bool {
	return s.found
}

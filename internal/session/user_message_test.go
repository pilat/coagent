package session

import "context"

// PrepareUserMessage keeps the content-only seam used by the skill invocation tests.
func (s *Session) PrepareUserMessage(ctx context.Context, message string) (string, error) {
	prepared, err := s.PrepareUserMessageDetailed(ctx, message)
	return prepared.Content, err
}

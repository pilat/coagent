package loader

// Service loads project artifacts and provides runtime access to them.
type Service struct {
	// WARNING: map iteration is non-deterministic — all List*() methods MUST sort
	// results, otherwise tool descriptions change on every call and break LLM cache.
	skills    map[string]*Skill
	subagents map[string]*Subagent
}

// New creates a loader whose server-owned inputs arrive with each run.
func New() *Service {
	return &Service{
		skills:    make(map[string]*Skill),
		subagents: make(map[string]*Subagent),
	}
}

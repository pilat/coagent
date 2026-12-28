package sessionwire

import (
	"fmt"
	"slices"
)

// sourceOverhead covers the JSON fields even when a document is empty.
const sourceOverhead = 100

// LimitSources budgets all instruction sources together, keeping context and settings.
// Files go first; whole sources then go in marketplace/global, skills/subagents order.
func LimitSources(sources *Sources) []string {
	lists := []*[]SourceFile{&sources.Skills, &sources.Subagents}
	total := skillSize(sources.Context) + skillSize(sources.HookSettings)

	for _, list := range lists {
		for _, source := range *list {
			total += skillSize(source)
		}
	}

	for index := range sources.Skills {
		source := &sources.Skills[index]

		if total <= maxSkillsBytes {
			break
		}

		if len(source.Files) == 0 && len(source.Skipped) == 0 {
			continue
		}

		size := skillSize(*source)
		source.Files = nil
		source.Skipped = []string{
			fmt.Sprintf("all of its other files (the sources together hold more than %d MB)", maxSkillsBytes>>20),
		}
		total += skillSize(*source) - size
	}
	var dropped []string

	for _, marketplace := range []bool{true, false} {
		for _, list := range lists {
			*list = slices.DeleteFunc(*list, func(source SourceFile) bool {
				if total <= maxSkillsBytes || (source.Plugin != "") != marketplace {
					return false
				}

				total -= skillSize(source)
				dropped = append(dropped, source.Path)

				return true
			})
		}
	}

	return dropped
}

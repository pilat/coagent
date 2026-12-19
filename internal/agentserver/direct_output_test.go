package agentserver

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

// One result row must fit the store's direct-output budget or the whole turn
// fails to commit; the batch fallback aggregates several children's outputs
// into one row, so capping lives on the commit path for both entry points.
func TestCapDirectOutput(t *testing.T) {
	t.Run("under budget stays intact", func(t *testing.T) {
		direct := []string{"a", "b", "c"}

		assert.Equal(t, direct, capDirectOutput(direct))
	})

	t.Run("count overflow keeps earliest and reports the rest", func(t *testing.T) {
		direct := []string{"dm-a", "dm-b", "dm-c", "dm-d", "dm-e", "dm-f"}

		capped := capDirectOutput(direct)

		require.Len(t, capped, sessionwire.MaxDirectMessages)
		assert.Equal(t, []string{"dm-a", "dm-b", "dm-c", "[direct output truncated: 3 messages omitted]"}, capped)
	})

	t.Run("empty messages are dropped without consuming budget", func(t *testing.T) {
		capped := capDirectOutput([]string{"", "dm-a", ""})

		assert.Equal(t, []string{"dm-a", "[direct output truncated: 2 messages omitted]"}, capped)
	})

	t.Run("oversized message is dropped for earlier ones", func(t *testing.T) {
		huge := strings.Repeat("x", sessionwire.MaxDirectMessageBytes+1)

		capped := capDirectOutput([]string{"a", huge, "b"})

		assert.Equal(t, []string{"a", "b", "[direct output truncated: 1 messages omitted]"}, capped)
	})

	t.Run("total byte overflow stops admission early", func(t *testing.T) {
		almost := strings.Repeat("x", sessionwire.MaxDirectTotalBytes/2)

		capped := capDirectOutput([]string{almost, almost, "tail"})

		// Two half-budget messages exactly fill the budget; the tail omits.
		assert.Equal(t, []string{almost, almost, "[direct output truncated: 1 messages omitted]"}, capped)
	})
}

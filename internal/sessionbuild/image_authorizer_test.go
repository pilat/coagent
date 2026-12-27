package sessionbuild

import (
	"testing"

	"github.com/pilat/coagent/internal/tool/builtin"
)

func TestAttachImageAuthorizerWithoutAccessPreservesNil(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		stack *builtin.Stack
	}{
		{name: "nil stack"},
		{name: "empty stack", stack: &builtin.Stack{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			authorizer := imageAuthorizer(tc.stack)
			// require.Nil also accepts an interface holding a nil pointer.
			if authorizer != nil {
				t.Fatalf("missing access must remain nil: session %T", authorizer)
			}
		})
	}
}

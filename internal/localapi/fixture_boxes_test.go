package localapi

import "context"

func (*apiBackend) RemoveBox(context.Context, int64, bool) error { return nil }

func (*apiBackend) ReplaceBox(context.Context, int64) error { return nil }

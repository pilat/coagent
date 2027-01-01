package localapi

import (
	"context"
	"fmt"
)

func (b *apiBackend) SpawnForApp(ctx context.Context, _ string, workDir, model string) (int64, error) {
	project, err := b.store.GetOrCreateProject(ctx, workDir)
	if err != nil {
		return 0, fmt.Errorf("create app test project: %w", err)
	}
	return b.CreateSession(ctx, project, "", model, nil)
}

func (b *apiBackend) SendForApp(
	ctx context.Context,
	_ string,
	id int64,
	text, key string,
	paths []string,
) (int64, error) {
	return b.SendToSessionResolved(ctx, id, text, key, paths)
}

func (b *apiBackend) StopForApp(ctx context.Context, _ string, id int64) (int64, error) {
	return b.SendToSessionResolved(ctx, id, "/stop", "", nil)
}

func (b *apiBackend) KillForApp(ctx context.Context, _ string, id int64) (int64, error) {
	return b.SendToSessionResolved(ctx, id, "/kill", "", nil)
}

func (*apiBackend) TurnOver(_ context.Context, id int64) (int64, bool, error) {
	return id, true, nil
}

func (b *apiBackend) SaveInputFileForApp(ctx context.Context, id int64, name string, content []byte) (string, error) {
	return b.SaveInputFile(ctx, id, name, content)
}

package whyml

import (
	"context"

	"gpma/framework/why3"
)

// Keep the public plugin API shared with existing callers.
type ProveConfig = why3.ProveConfig
type GoalResult = why3.GoalResult

func Prove(ctx context.Context, cfg ProveConfig, path string) ([]GoalResult, error) {
	return why3.Prove(ctx, cfg, path)
}

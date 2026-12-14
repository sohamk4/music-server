package worker

import (
	"fmt"

	"github.com/hibiken/asynq"
)

// Permanent marks an error as non-retryable.
func Permanent(format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, asynq.SkipRetry)...)
}

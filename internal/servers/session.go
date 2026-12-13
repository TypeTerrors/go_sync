package servers

import (
	"context"
	"fmt"
)

// WithReplicaOnly prohibits the creation of authoritative local revisions.
// Session receivers still use the same verified pull/apply path, including its
// final uncached local-content check. Changes to received files become errors.
func WithReplicaOnly() Option {
	return func(e *Engine) error { e.replicaOnly = true; e.skipInitialScan = true; return nil }
}

// TransferBudget bounds aggregate payload traffic for every engine in a daemon.
// It must be created once and shared before any engine starts serving traffic.
type TransferBudget struct{ limits *transferLimits }

// AcquireDownload and AcquireUpload let the download service share the same
// admission and rate limits as transfer sessions and permanent sync.
func (b *TransferBudget) AcquireDownload(ctx context.Context) (func(), error) {
	return acquire(ctx, b.limits.receive)
}

func (b *TransferBudget) AcquireUpload(ctx context.Context, size int64) (func(), error) {
	release, err := acquire(ctx, b.limits.send)
	if err != nil {
		return nil, err
	}
	if err = b.limits.waitBandwidth(ctx, size); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func NewTransferBudget(concurrent int, rate, quantum int64) (*TransferBudget, error) {
	if concurrent < 1 || concurrent > 64 || rate < 0 || quantum < 0 || quantum > 0 && quantum < defaultBlockSize {
		return nil, fmt.Errorf("invalid shared transfer limits")
	}
	return &TransferBudget{newTransferLimits(concurrent, rate, quantum)}, nil
}

func WithTransferBudget(b *TransferBudget) Option {
	return func(e *Engine) error {
		if b == nil || b.limits == nil {
			return fmt.Errorf("missing transfer budget")
		}
		e.limits = b.limits
		return nil
	}
}

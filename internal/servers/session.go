package servers

import "fmt"

// WithReplicaOnly prohibits the creation of authoritative local revisions.
// Session receivers still use the same verified pull/apply path, including its
// final uncached local-content check. Changes to received files become errors.
func WithReplicaOnly() Option {
	return func(e *Engine) error { e.replicaOnly = true; e.skipInitialScan = true; return nil }
}

// TransferBudget bounds aggregate payload traffic for every engine in a daemon.
// It must be created once and shared before any engine starts serving traffic.
type TransferBudget struct{ limits *transferLimits }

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

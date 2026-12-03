package providers

import "context"

// BackgroundRunner runs work that must not delay, nor be observable from,
// the response of the request that triggered it (e.g. sending an email whose
// existence would reveal that an account exists).
type BackgroundRunner interface {
	// Go starts task detached from ctx: it keeps the values of ctx (trace,
	// request id) but outlives its cancellation. A failure is logged, never
	// returned. It must not be called inside TxManager.WithinTx: the task
	// would inherit a transaction that is closed by the time it runs.
	Go(ctx context.Context, name string, task func(ctx context.Context) error)
}

package providers

import "context"

// TxManager is the application-level unit of work.
//
// WithinTx runs fn inside a database transaction. The transaction travels in
// the context handed to fn, and every repository called with that context
// takes part in it. Returning an error rolls everything back. Nested calls
// join the outer transaction.
//
// Only database writes belong inside fn: calls to external systems (payment
// gateway, SMTP) must stay outside so a slow peer never holds a transaction.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

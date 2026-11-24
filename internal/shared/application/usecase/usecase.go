// Package usecase defines the input port every application use case implements.
//
// Driving adapters (HTTP controllers, middlewares, other modules' contract
// adapters) depend on this interface, never on a concrete use case. That is
// what lets cross-cutting concerns be attached as decorators.
package usecase

import "context"

// UseCase is a single application operation: it takes a request model and
// returns a response model.
type UseCase[In, Out any] interface {
	Execute(ctx context.Context, in In) (Out, error)
}

// None is the response model of use cases that only succeed or fail.
type None struct{}

package usersusecases_test

import (
	"context"

	"golang_boilerplate_module/internal/modules/users/usersdomain"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

type mockUserRepo struct {
	addFn                   func(ctx context.Context, u *usersdomain.User) (*usersdomain.User, error)
	getByIDFn               func(ctx context.Context, id int64) (*usersdomain.User, error)
	getByEmailFn            func(ctx context.Context, email string) (*usersdomain.User, error)
	updateFn                func(ctx context.Context, id int64, updates map[string]any) (*usersdomain.User, error)
	deleteFn                func(ctx context.Context, id int64) error
	deleteAllFn             func(ctx context.Context) error
	updateGatewayCustomerFn func(ctx context.Context, userID int64, gatewayName, gatewayCustomerID string) error
}

func (m *mockUserRepo) Add(ctx context.Context, u *usersdomain.User) (*usersdomain.User, error) {
	if m.addFn != nil {
		return m.addFn(ctx, u)
	}
	return u, nil
}

func (m *mockUserRepo) GetByID(ctx context.Context, id int64) (*usersdomain.User, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockUserRepo) GetByEmail(ctx context.Context, email string) (*usersdomain.User, error) {
	if m.getByEmailFn != nil {
		return m.getByEmailFn(ctx, email)
	}
	return nil, nil
}

func (m *mockUserRepo) UpdateByID(ctx context.Context, id int64, updates map[string]any) (*usersdomain.User, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, updates)
	}
	return nil, nil
}

func (m *mockUserRepo) DeleteByID(ctx context.Context, id int64) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockUserRepo) DeleteAll(ctx context.Context) error {
	if m.deleteAllFn != nil {
		return m.deleteAllFn(ctx)
	}
	return nil
}

func (m *mockUserRepo) UpdateGatewayCustomer(ctx context.Context, userID int64, gatewayName, gatewayCustomerID string) error {
	if m.updateGatewayCustomerFn != nil {
		return m.updateGatewayCustomerFn(ctx, userID, gatewayName, gatewayCustomerID)
	}
	return nil
}

type mockLogger struct{}

func (l *mockLogger) Info(msg string, fields ...any)                       {}
func (l *mockLogger) Warn(msg string, fields ...any)                       {}
func (l *mockLogger) Error(msg string, fields ...any)                      {}
func (l *mockLogger) Debug(msg string, fields ...any)                      {}
func (l *mockLogger) Sync() error                                          { return nil }
func (l *mockLogger) With(args ...any) providers.LoggerProvider            { return l }
func (l *mockLogger) WithContext(context.Context) providers.LoggerProvider { return l }

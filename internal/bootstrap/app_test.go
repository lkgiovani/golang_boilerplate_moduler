package bootstrap

import (
	"testing"

	"go.uber.org/fx"
)

// TestAppGraph checks that every dependency in the fx graph can be resolved,
// without running any constructor (so it needs no database or Redis).
func TestAppGraph(t *testing.T) {
	if err := fx.ValidateApp(App); err != nil {
		t.Fatalf("fx graph is invalid: %v", err)
	}
}

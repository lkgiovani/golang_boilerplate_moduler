package health

import (
	"context"
	"errors"
	"testing"

	"golang_boilerplate_module/internal/shared/domain/errs"
)

type stubCheck struct {
	name string
	err  error
}

func (s stubCheck) Name() string                { return s.name }
func (s stubCheck) Check(context.Context) error { return s.err }

func TestReadiness_AllHealthy(t *testing.T) {
	report, err := Readiness(context.Background(), []Check{stubCheck{name: "database"}, stubCheck{name: "redis"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report.Status != StatusHealthy || len(report.Components) != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
	for name, component := range report.Components {
		if component.Status != StatusHealthy {
			t.Errorf("%s should be healthy", name)
		}
	}
}

func TestReadiness_FailingComponent(t *testing.T) {
	cause := errors.New("connection refused")
	report, err := Readiness(context.Background(), []Check{stubCheck{name: "database"}, stubCheck{name: "redis", err: cause}})

	if errs.ErrorCode(err) != errs.EUNAVAILABLE {
		t.Fatalf("expected EUNAVAILABLE, got %v", err)
	}
	if !errors.Is(err, cause) || !errs.IsReportable(err) {
		t.Fatal("the failure must carry its cause and be reportable")
	}
	if errs.ErrorMessage(err) != "redis not ready" {
		t.Fatalf("the message must name the failing component, got %q", errs.ErrorMessage(err))
	}
	if report.Status != StatusUnhealthy || report.Components["redis"].Status != StatusUnhealthy || report.Components["database"].Status != StatusHealthy {
		t.Fatalf("unexpected report: %+v", report)
	}
}

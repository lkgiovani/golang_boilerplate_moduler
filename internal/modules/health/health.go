// Package health exposes the liveness and readiness probes.
//
// It is deliberately a single flat package: a probe has no business rules,
// so it gets no domain, repository or use case layers.
package health

import (
	"context"

	"golang_boilerplate_module/internal/shared/domain/errs"
)

// Status is the health of the service or of one of its dependencies.
type Status string

const (
	StatusHealthy   Status = "healthy"
	StatusUnhealthy Status = "unhealthy"
)

// Check probes one dependency the service needs to serve requests.
type Check interface {
	Name() string
	Check(ctx context.Context) error
}

// ComponentReport is the outcome of one Check.
type ComponentReport struct {
	Status Status `json:"status"`
}

// Report is the readiness of the service.
type Report struct {
	Status     Status                     `json:"status"`
	Components map[string]ComponentReport `json:"components"`
}

// Readiness runs every check. The service is ready only when all of them
// pass; otherwise the first failing component is returned as an
// EUNAVAILABLE error (503).
func Readiness(ctx context.Context, checks []Check) (Report, error) {
	report := Report{Status: StatusHealthy, Components: make(map[string]ComponentReport, len(checks))}

	var failure *errs.Error
	for _, check := range checks {
		if err := check.Check(ctx); err != nil {
			report.Status = StatusUnhealthy
			report.Components[check.Name()] = ComponentReport{Status: StatusUnhealthy}
			if failure == nil {
				failure = notReady(check.Name(), err)
			}
			continue
		}
		report.Components[check.Name()] = ComponentReport{Status: StatusHealthy}
	}

	if failure != nil {
		return report, failure
	}
	return report, nil
}

func notReady(component string, cause error) *errs.Error {
	e := errs.Wrap(errs.EUNAVAILABLE, cause, "%s not ready", component)
	e.Reportable = true
	e.Metadata = map[string]any{"component": component}
	return e
}

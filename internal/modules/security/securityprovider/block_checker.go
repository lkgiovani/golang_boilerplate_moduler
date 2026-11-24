// Package securityprovider implements the module's public contract
// (securitycontract) on top of its use cases.
package securityprovider

import (
	"context"

	"golang_boilerplate_module/internal/modules/security/application/securityusecases"
	"golang_boilerplate_module/internal/modules/security/securitycontract"
	"golang_boilerplate_module/internal/modules/security/securitydomain"
	"golang_boilerplate_module/internal/shared/application/usecase"
)

type blockChecker struct {
	check usecase.UseCase[securityusecases.CheckBlockInput, securityusecases.CheckBlockOutput]
}

// NewBlockChecker exposes CheckBlock as securitycontract.BlockChecker.
func NewBlockChecker(check usecase.UseCase[securityusecases.CheckBlockInput, securityusecases.CheckBlockOutput]) securitycontract.BlockChecker {
	return &blockChecker{check: check}
}

func (b *blockChecker) IsBlocked(ctx context.Context, userID int64) (securitycontract.BlockStatus, error) {
	out, err := b.check.Execute(ctx, securityusecases.CheckBlockInput{UserID: userID})
	if err != nil {
		return securitycontract.BlockStatus{}, err
	}
	return securitycontract.BlockStatus{Blocked: out.Blocked, Reason: out.Reason, BlockedUntil: out.BlockedUntil}, nil
}

type activityReporter struct {
	record usecase.UseCase[securityusecases.RecordActivityInput, usecase.None]
}

// NewActivityReporter exposes RecordActivity as securitycontract.ActivityReporter.
func NewActivityReporter(record usecase.UseCase[securityusecases.RecordActivityInput, usecase.None]) securitycontract.ActivityReporter {
	return &activityReporter{record: record}
}

func (r *activityReporter) Report(ctx context.Context, a securitycontract.Activity) error {
	_, err := r.record.Execute(ctx, securityusecases.RecordActivityInput{
		UserID:       a.UserID,
		UserIsAdmin:  a.UserIsAdmin,
		ActivityType: securitydomain.ActivityType(a.Type),
		Severity:     securitydomain.Severity(a.Severity),
		Endpoint:     a.Endpoint,
		IPAddress:    a.IPAddress,
		UserAgent:    a.UserAgent,
		Details:      a.Details,
	})
	return err
}

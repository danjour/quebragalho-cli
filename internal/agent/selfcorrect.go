package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/trace"
	"github.com/quebragalho-dev/quebragalho-cli/internal/verify"
)

const defaultSelfCorrectMaxAttempts = 3

type projectVerifier interface {
	Verify(ctx context.Context) (verify.Report, error)
}

type SelfCorrectConfig struct {
	Enabled           bool
	MaxAttempts       int
	IncludeTests      bool
	ReusePassedChecks bool
	Autonomy          string // low | medium | high
}

type Outcome string

const (
	OutcomeDisabled     Outcome = "disabled" // self-correct off, or nothing to check
	OutcomePassed       Outcome = "passed"   // verification passed; nothing to do
	OutcomeInconclusive Outcome = "inconclusive"
	OutcomeCorrecting   Outcome = "correcting" // failed; feedback issued for the model to fix
	OutcomeReported     Outcome = "reported"   // failed; low autonomy, reported but no auto-fix
	OutcomeAborted      Outcome = "aborted"    // failed but the correction budget is exhausted
)

type CorrectionReport struct {
	VerifyReport  verify.Report
	InspectErrors []string
	Failed        bool
}

type SelfCorrector struct {
	verifier projectVerifier
	cfg      SelfCorrectConfig
	attempts int
}

func NewSelfCorrector(verifier projectVerifier, cfg SelfCorrectConfig) *SelfCorrector {
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = defaultSelfCorrectMaxAttempts
	}
	return &SelfCorrector{verifier: verifier, cfg: cfg}
}

func (sc *SelfCorrector) AfterEdit(ctx context.Context, changedFiles []string) (string, Outcome) {
	if sc == nil || !sc.cfg.Enabled || len(changedFiles) == 0 {
		return "", OutcomeDisabled
	}

	report := sc.inspect(ctx)
	if !report.Failed {
		if hasVerifyTimeout(report.VerifyReport) {
			return verifyTimeoutNotice, OutcomeInconclusive
		}
		if sc.cfg.ReusePassedChecks && len(report.VerifyReport.Results) > 0 {
			checks := make([]string, 0, len(report.VerifyReport.Results))
			for _, result := range report.VerifyReport.Results {
				checks = append(checks, result.Name)
			}
			return "Workspace checks passed: " + strings.Join(checks, ", ") +
				". These are supporting evidence, not proof that the task is done.", OutcomePassed
		}
		return "", OutcomePassed
	}

	if !autonomyAllowsAutoCorrect(sc.cfg.Autonomy) {
		return sc.feedback(report, false), OutcomeReported
	}

	if sc.attempts >= sc.cfg.MaxAttempts {
		return abortedSelfCorrectNotice(sc.cfg.MaxAttempts), OutcomeAborted
	}
	sc.attempts++
	return sc.feedback(report, true), OutcomeCorrecting
}

func (sc *SelfCorrector) inspect(ctx context.Context) CorrectionReport {
	var report CorrectionReport

	if sc.cfg.IncludeTests && sc.verifier != nil {
		verifySpan := trace.FromContext(ctx).Span(trace.SpanVerification)
		vr, err := sc.verifier.Verify(ctx)
		verifySpan.End()
		if err != nil {
			report.InspectErrors = append(report.InspectErrors, fmt.Sprintf("verification could not run: %v", err))
			report.Failed = true
		} else {
			report.VerifyReport = vr
			if !vr.OK && !hasOnlyVerifyTimeouts(vr) {
				report.Failed = true
			}
		}
	}
	return report
}

func (sc *SelfCorrector) feedback(report CorrectionReport, corrective bool) string {
	var b strings.Builder
	if corrective {
		b.WriteString("Verification failed after your edit. Fix these and continue:\n")
	} else {
		b.WriteString("Verification failed after your edit (auto-correction is off at low autonomy; reporting only):\n")
	}

	for _, msg := range report.InspectErrors {
		fmt.Fprintf(&b, "could not verify after edit: %s\n", msg)
	}
	for _, result := range report.VerifyReport.Results {
		if result.Status == verify.StatusPass || isInconclusiveTimeout(result) {
			continue
		}
		fmt.Fprintf(&b, "%s (%s): %s\n", result.Name, strings.Join(result.Command, " "), result.Status)
		for _, line := range verifyResultLines(result) {
			b.WriteString("  " + line + "\n")
		}
	}
	if hasVerifyTimeout(report.VerifyReport) {
		b.WriteString(verifyTimeoutNotice + "\n")
	}

	return strings.TrimRight(redaction.RedactString(b.String(), redaction.Options{}), "\n")
}

const verifyTimeoutNotice = "Project checks did not finish within the verification time limit, so the result is inconclusive, not a failure. Do not change working code just because of this; look into it only if your change could make the checks hang or run much slower."

func hasVerifyTimeout(report verify.Report) bool {
	for _, result := range report.Results {
		if isInconclusiveTimeout(result) {
			return true
		}
	}
	return false
}

func hasOnlyVerifyTimeouts(report verify.Report) bool {
	sawTimeout := false
	for _, result := range report.Results {
		if isInconclusiveTimeout(result) {
			sawTimeout = true
			continue
		}
		if result.Status != verify.StatusPass {
			return false
		}
	}
	return sawTimeout
}

func isInconclusiveTimeout(result verify.Result) bool {
	return result.TimedOut && result.Status == verify.StatusError &&
		(result.TestSummary == nil || result.TestSummary.Failed == 0)
}

func verifyResultLines(result verify.Result) []string {
	if result.OutputSummary != nil && len(result.OutputSummary.Lines) > 0 {
		return result.OutputSummary.Lines
	}
	for _, candidate := range []string{result.Stderr, result.Stdout, result.Error} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return strings.Split(trimmed, "\n")
		}
	}
	return nil
}

func autonomyAllowsAutoCorrect(autonomy string) bool {
	switch strings.ToLower(strings.TrimSpace(autonomy)) {
	case "medium", "high":
		return true
	default:
		return false
	}
}

func abortedSelfCorrectNotice(maxAttempts int) string {
	return fmt.Sprintf("Verification is still failing after %d self-correction attempts; stopping auto-correction. Review the remaining failures and decide how to proceed.", maxAttempts)
}

type detectPlanVerifier struct {
	root    string
	options verify.RunOptions
}

func NewProjectVerifier(workspaceRoot string) projectVerifier {
	return detectPlanVerifier{root: workspaceRoot}
}

func (v detectPlanVerifier) Verify(ctx context.Context) (verify.Report, error) {
	plan, err := verify.DetectPlan(v.root)
	if err != nil {
		return verify.Report{}, err
	}
	return verify.Run(ctx, plan, v.options), nil
}

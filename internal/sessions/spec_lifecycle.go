package sessions

import (
	"fmt"
	"strings"
)

type specPhase int

const (
	specEmpty specPhase = iota
	specDraftPhase
	specApprovedPhase
	specRejectedPhase
)

func (p specPhase) String() string {
	switch p {
	case specDraftPhase:
		return "draft"
	case specApprovedPhase:
		return "approved"
	case specRejectedPhase:
		return "rejected"
	default:
		return "empty"
	}
}

func (s SpecStatus) String() string { return string(s) }

func specPhaseOf(status SpecStatus) specPhase {
	switch status {
	case SpecStatusDraft:
		return specDraftPhase
	case SpecStatusApproved:
		return specApprovedPhase
	case SpecStatusRejected:
		return specRejectedPhase
	default:
		return specEmpty
	}
}

type specTransitionKey struct {
	from    specPhase
	to      specPhase
	hasImpl bool
}

var specTransitionTable = map[specTransitionKey]bool{
	{specEmpty, specDraftPhase, false}:            true,
	{specDraftPhase, specDraftPhase, false}:       true,
	{specDraftPhase, specApprovedPhase, false}:    true,
	{specDraftPhase, specRejectedPhase, false}:    true,
	{specApprovedPhase, specApprovedPhase, false}: true,
	{specApprovedPhase, specApprovedPhase, true}:  true,
	{specApprovedPhase, specRejectedPhase, false}: true,
	{specRejectedPhase, specRejectedPhase, false}: true,
}

func specLegal(from, to specPhase, hasImpl bool) bool {
	return specTransitionTable[specTransitionKey{from: from, to: to, hasImpl: hasImpl}]
}

func transitionSpecRecord(session *Metadata, input RecordSpecInput, status SpecStatus) (EventType, error) {
	from := specPhaseOf(session.SpecStatus)
	to := specPhaseOf(status)
	hasImpl := strings.TrimSpace(session.SpecImplSessionID) != ""
	if !specLegal(from, to, hasImpl) {
		return "", fmt.Errorf("qg spec illegal transition %q -> %q", from, to)
	}
	if specID := strings.TrimSpace(input.SpecID); specID != "" {
		session.SpecID = specID
	}
	if path := strings.TrimSpace(input.SpecFilePath); path != "" {
		session.SpecFilePath = path
	}
	session.SpecStatus = status
	if modelID := strings.TrimSpace(input.SpecDraftModelID); modelID != "" {
		session.SpecDraftModelID = modelID
	}
	if reasoning := strings.TrimSpace(input.SpecDraftReasoning); reasoning != "" {
		session.SpecDraftReasoning = reasoning
	}
	if comment := strings.TrimSpace(input.SpecUserComment); comment != "" {
		session.SpecUserComment = comment
	}
	if reason := strings.TrimSpace(input.SpecRejectReason); reason != "" {
		session.SpecRejectReason = reason
	}
	if sourceID := strings.TrimSpace(input.SpecSourceSessionID); sourceID != "" {
		session.SpecSourceSessionID = sourceID
	}
	if implID := strings.TrimSpace(input.SpecImplSessionID); implID != "" {
		session.SpecImplSessionID = implID
	}
	return specEventType(status), nil
}

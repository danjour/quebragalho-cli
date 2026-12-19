package mcp

import (
	"fmt"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

type memberState int

const (
	memberDisabled memberState = iota
	memberSkipped
	memberNeedsAuth
	memberLive
	memberClosed
)

func (s memberState) String() string {
	switch s {
	case memberDisabled:
		return "disabled"
	case memberSkipped:
		return "skipped"
	case memberNeedsAuth:
		return "needs_auth"
	case memberLive:
		return "live"
	case memberClosed:
		return "closed"
	default:
		return "unknown"
	}
}

type memberEvent int

const (
	memberEventReconnect memberEvent = iota
	memberEventAdopt
	memberEventFail
	memberEventClose
)

func (e memberEvent) String() string {
	switch e {
	case memberEventReconnect:
		return "reconnect"
	case memberEventAdopt:
		return "adopt"
	case memberEventFail:
		return "fail"
	case memberEventClose:
		return "close"
	default:
		return "unknown"
	}
}

func legalMemberTransition(from memberState, event memberEvent) (to memberState, ok bool) {
	switch from {
	case memberDisabled:
		return from, false
	case memberSkipped:
		switch event {
		case memberEventReconnect, memberEventAdopt:
			return memberLive, true
		case memberEventFail:
			return memberSkipped, true
		case memberEventClose:
			return memberClosed, true
		}
		return from, false
	case memberNeedsAuth:
		switch event {
		case memberEventReconnect, memberEventAdopt, memberEventFail:
			return memberNeedsAuth, true
		case memberEventClose:
			return memberClosed, true
		}
		return from, false
	case memberLive:
		switch event {
		case memberEventReconnect, memberEventAdopt:
			return memberLive, true
		case memberEventClose:
			return memberClosed, true
		}
		return from, false
	case memberClosed:
		return from, false
	}
	return from, false
}

func (runtime *Runtime) membershipLocked(name string) memberState {
	if runtime.disabled[name] {
		return memberDisabled
	}
	for _, skipped := range runtime.skipped {
		if skipped.Name == name {
			return memberSkipped
		}
	}
	for _, server := range runtime.servers {
		if server.Name != name {
			continue
		}
		if serverRequiresOAuth(server) && !hasUsableOAuthToken(server) {
			return memberNeedsAuth
		}
		return memberLive
	}
	return memberLive
}

func disabledServerError(serverName string) error {
	return fmt.Errorf("%s", i18n.T(i18n.FinalMCPServerDisabled, serverName, serverName))
}

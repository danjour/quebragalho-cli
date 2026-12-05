package mcp

type connState int

const (
	connAlive connState = iota
	connDead
	connClosed
)

func (s connState) String() string {
	switch s {
	case connAlive:
		return "alive"
	case connDead:
		return "dead"
	case connClosed:
		return "closed"
	default:
		return "unknown"
	}
}

type connEvent int

const (
	connEventAcquire connEvent = iota
	connEventRelease
	connEventMarkDead
	connEventSwap
	connEventClose
)

func (e connEvent) String() string {
	switch e {
	case connEventAcquire:
		return "acquire"
	case connEventRelease:
		return "release"
	case connEventMarkDead:
		return "markDead"
	case connEventSwap:
		return "swap"
	case connEventClose:
		return "close"
	default:
		return "unknown"
	}
}

func legalConnTransition(from connState, event connEvent) (to connState, ok bool) {
	switch from {
	case connAlive:
		switch event {
		case connEventAcquire, connEventRelease:
			return connAlive, true
		case connEventMarkDead:
			return connDead, true
		case connEventSwap:
			return connAlive, true
		case connEventClose:
			return connClosed, true
		}
		return from, false
	case connDead:
		switch event {
		case connEventAcquire, connEventRelease:
			return connDead, true
		case connEventMarkDead:
			return connDead, true
		case connEventSwap:
			return connAlive, true
		case connEventClose:
			return connClosed, true
		}
		return from, false
	case connClosed:
		if event == connEventRelease {
			return connClosed, true
		}
		return from, false
	}
	return from, false
}

package tools

import (
	"math/big"
	"strings"
	"sync"
)

// mediaQuotes stores approved spend quotes keyed by canonical arguments, for
// single use by the run that the approval released. SpendingApprovalReason
// records the price the human saw; Run consumes the entry and refuses when
// the quote is missing or the recalculated price grew — the approved price
// is the executed price, never a stale one. Each tool instance keeps its
// own store; entries from a denied run linger until overwritten by the next
// approval of the same arguments.
type mediaQuotes struct {
	mu    sync.Mutex
	byKey map[string]string
}

// store records the approved PriceBRL for canonical arguments.
func (q *mediaQuotes) store(key, priceBRL string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.byKey == nil {
		q.byKey = map[string]string{}
	}
	q.byKey[key] = priceBRL
}

// consume returns the approved PriceBRL and deletes the entry: one approval,
// one run. ok is false when no approval covers these arguments.
func (q *mediaQuotes) consume(key string) (priceBRL string, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	priceBRL, ok = q.byKey[key]
	if ok {
		delete(q.byKey, key)
	}
	return priceBRL, ok
}

// mediaQuoteKey joins canonical argument values with a separator that never
// appears in model ids, resolutions, or ratios.
func mediaQuoteKey(parts ...string) string {
	return strings.Join(parts, "\x00")
}

// quotePriceHigher reports whether the recalculated price exceeds the
// approved one. Unparseable values fail closed: without two readable
// numbers there is no proven price match.
func quotePriceHigher(recalculated, approved string) bool {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(recalculated))
	if !ok {
		return true
	}
	a, ok := new(big.Rat).SetString(strings.TrimSpace(approved))
	if !ok {
		return true
	}
	return r.Cmp(a) > 0
}

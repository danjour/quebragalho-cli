package sessions

import "fmt"

func (store *Store) pruneOrphanBlobs(sessionID string) (int, error) {
	if !ValidSessionID(sessionID) {
		return 0, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	unlock, err := store.lockSession(sessionID)
	if err != nil {
		return 0, err
	}
	defer unlock()
	return store.pruneOrphanBlobsLocked(sessionID)
}

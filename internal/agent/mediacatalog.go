package agent

import "sync"

// MediaCatalog is the thread-safe, asynchronously-filled image-model catalog
// behind the explicit-model gate. The CLI fetches /v1/models in the
// background after startup and publishes the result here; until then Models
// returns nil and the gate fails closed, so a slow or unreachable gateway
// can never stall startup.
type MediaCatalog struct {
	mu     sync.Mutex
	models []MediaModel
}

// NewMediaCatalog builds an empty catalog. Nothing matches until Publish.
func NewMediaCatalog() *MediaCatalog {
	return &MediaCatalog{}
}

// Publish installs the fetched catalog. The first publish wins; later ones
// are ignored so a flapping gateway cannot swap models mid-session.
func (c *MediaCatalog) Publish(models []MediaModel) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.models != nil {
		return
	}
	c.models = models
}

// Models returns the published catalog, or nil while the background fetch
// has not completed (or found no image models).
func (c *MediaCatalog) Models() []MediaModel {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.models
}

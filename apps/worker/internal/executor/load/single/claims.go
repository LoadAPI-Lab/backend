package single

import (
	"sync"
	"worker/internal/neterror"
)

type sampleClaims struct {
	mu     sync.Mutex
	codes  map[int]bool
	errors map[neterror.Category]bool
}

func newSampleClaims() *sampleClaims {
	return &sampleClaims{
		codes:  make(map[int]bool),
		errors: make(map[neterror.Category]bool),
	}
}

func (c *sampleClaims) status(code int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.codes[code] {
		return false
	}
	c.codes[code] = true
	return true
}

func (c *sampleClaims) error(category neterror.Category) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.errors[category] {
		return false
	}
	c.errors[category] = true
	return true
}

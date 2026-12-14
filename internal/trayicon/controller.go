package trayicon

import (
	"math/rand/v2"
	"sync"
	"time"
)

// Controller owns the die's current face and colour theme and pushes new icons
// to the tray through set.
type Controller struct {
	mu    sync.Mutex
	face  int
	store string
	set   func([]byte)
	cache map[cacheKey][]byte
	last  time.Time // last hover event, to tell "mouse entered" from "mouse still moving"
}

type cacheKey struct {
	face  int
	store string
}

// hoverGap: mouse movement after at least this long without any counts as the
// mouse entering the icon again.
const hoverGap = 400 * time.Millisecond

// NewController starts on face 5 (the app's original icon) in the given
// store's colours. It does not touch the tray until a face or theme changes.
func NewController(set func([]byte), store string) *Controller {
	return &Controller{face: 5, store: store, set: set, cache: map[cacheKey][]byte{}}
}

func (c *Controller) iconLocked() []byte {
	k := cacheKey{c.face, c.store}
	if b, ok := c.cache[k]; ok {
		return b
	}
	b := ICO(c.face, ThemeFor(c.store))
	c.cache[k] = b
	return b
}

// SetTheme re-colours the die for a store (e.g. after launching one of its games).
func (c *Controller) SetTheme(store string) {
	c.mu.Lock()
	if store == c.store {
		c.mu.Unlock()
		return
	}
	c.store = store
	b := c.iconLocked()
	c.mu.Unlock()
	c.set(b)
}

// Hover is called for every mouse-move over the icon. When the mouse has just
// arrived it rolls the die to a different face.
func (c *Controller) Hover() {
	now := time.Now()
	c.mu.Lock()
	entered := now.Sub(c.last) > hoverGap
	c.last = now
	if !entered {
		c.mu.Unlock()
		return
	}
	next := rand.IntN(5) + 1 // 1..5, shifted past the current face so it always changes
	if next >= c.face {
		next++
	}
	c.face = next
	b := c.iconLocked()
	c.mu.Unlock()
	c.set(b)
}

// Face returns the face currently shown (1-6).
func (c *Controller) Face() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.face
}

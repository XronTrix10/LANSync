package power

import "sync"

// Manager prevents system sleep while one or more transfers are active.
// It is reference-counted and safe for concurrent use.
type Manager struct {
	mu    sync.Mutex
	count int
	stop  func()
}

func NewManager() *Manager {
	return &Manager{}
}

// Acquire increments the active transfer count and enables sleep inhibition
// when transitioning from 0 to 1.
func (m *Manager) Acquire() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.count++
	if m.count == 1 {
		m.stop = acquireInhibit()
	}
}

// Release decrements the active transfer count and disables sleep inhibition
// when transitioning from 1 to 0.
func (m *Manager) Release() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.count <= 0 {
		m.count = 0
		return
	}
	m.count--
	if m.count == 0 && m.stop != nil {
		m.stop()
		m.stop = nil
	}
}

// Close unconditionally releases any active sleep inhibition.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.count = 0
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
}

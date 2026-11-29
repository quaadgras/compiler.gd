// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"sync"
	"sync/atomic"
	"unsafe"
)

// What cmd/cc's <mutex> and <condition_variable> are: std::mutex,
// std::recursive_mutex and std::condition_variable hold these Go values
// (std::__go_mutex, __go_rmutex and __go_cond: cmd/cc's goTypes), and
// internal/c23/cxx's functions lock and wait on them. Unlike a
// pthread_mutex_t, whose bytes C may copy, a C++ mutex is an object
// that is never copied, so it can be Go's own: no lookup of its
// address, and nothing converted.

// A CxxMutex is a std::mutex: Go's own.
type CxxMutex = sync.Mutex

// A CxxRecursiveMutex is a std::recursive_mutex: the goroutine (a C++
// thread) that holds it locks it again by counting. owner is the address
// of its table (GSelf), which it keeps while it holds the mutex: an
// address, not a pointer, which would be converted and stored with
// checks on every lock.
type CxxRecursiveMutex struct {
	mu    sync.Mutex
	count int32
	owner atomic.Uintptr
}

func (m *CxxRecursiveMutex) Lock() {
	self := uintptr(unsafe.Pointer(GSelf()))
	if m.owner.Load() == self {
		m.count++
		return
	}
	m.mu.Lock()
	m.owner.Store(self)
	m.count = 1
}

func (m *CxxRecursiveMutex) TryLock() bool {
	self := uintptr(unsafe.Pointer(GSelf()))
	if m.owner.Load() == self {
		m.count++
		return true
	}
	if !m.mu.TryLock() {
		return false
	}
	m.owner.Store(self)
	m.count = 1
	return true
}

func (m *CxxRecursiveMutex) Unlock() {
	if m.count--; m.count > 0 {
		return
	}
	m.owner.Store(0)
	m.mu.Unlock()
}

// A CxxCond is a std::condition_variable: its waiters in order, each
// woken by its channel's closing.
type CxxCond struct {
	mu         sync.Mutex
	head, tail *condWaiter
}

type condWaiter struct {
	ch   chan struct{}
	next *condWaiter
}

// Wait unlocks m, waits for Signal or Broadcast, and locks m again.
func (c *CxxCond) Wait(m *CxxMutex) {
	w := &condWaiter{ch: make(chan struct{})}
	c.mu.Lock()
	if c.tail == nil {
		c.head = w
	} else {
		c.tail.next = w
	}
	c.tail = w
	c.mu.Unlock()
	m.Unlock()
	<-w.ch
	m.Lock()
}

// Signal wakes the waiter that has waited longest, if any.
func (c *CxxCond) Signal() {
	c.mu.Lock()
	w := c.head
	if w != nil {
		c.head = w.next
		if c.head == nil {
			c.tail = nil
		}
	}
	c.mu.Unlock()
	if w != nil {
		close(w.ch)
	}
}

// Broadcast wakes every waiter.
func (c *CxxCond) Broadcast() {
	c.mu.Lock()
	w := c.head
	c.head, c.tail = nil, nil
	c.mu.Unlock()
	for ; w != nil; w = w.next {
		close(w.ch)
	}
}

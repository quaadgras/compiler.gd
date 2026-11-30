// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cxx

import (
	"internal/c23"
	"time"
)

// The functions of <mutex> and <condition_variable>, on the Go values
// that std::mutex, std::recursive_mutex and std::condition_variable
// hold (internal/c23's cxxsync.go). Each Init makes its object a new
// one: what a constructor starts with, in memory that held anything.

func MutexInit(m *c23.CxxMutex)             { *m = c23.CxxMutex{} }
func MutexLock(m *c23.CxxMutex)             { m.Lock() }
func MutexTryLock(m *c23.CxxMutex) c23.Bool { return c23.Bool(c23.B2I(m.TryLock())) }
func MutexUnlock(m *c23.CxxMutex)           { m.Unlock() }

func RecursiveMutexInit(m *c23.CxxRecursiveMutex)             { *m = c23.CxxRecursiveMutex{} }
func RecursiveMutexLock(m *c23.CxxRecursiveMutex)             { m.Lock() }
func RecursiveMutexTryLock(m *c23.CxxRecursiveMutex) c23.Bool { return c23.Bool(c23.B2I(m.TryLock())) }
func RecursiveMutexUnlock(m *c23.CxxRecursiveMutex)           { m.Unlock() }

func CondInit(c *c23.CxxCond)                  { *c = c23.CxxCond{} }
func CondWait(c *c23.CxxCond, m *c23.CxxMutex) { c.Wait(m) }
func CondWaitFor(c *c23.CxxCond, m *c23.CxxMutex, ns c23.Long) c23.Bool {
	return c23.Bool(c23.B2I(c.WaitFor(m, time.Duration(ns))))
}
func CondSignal(c *c23.CxxCond)    { c.Signal() }
func CondBroadcast(c *c23.CxxCond) { c.Broadcast() }

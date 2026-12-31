//go:build windows

package app

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGioAcquireFontLeaseSharesView(t *testing.T) {
	root := os.Getenv("WINDIR")
	if root == "" {
		root = os.Getenv("SystemRoot")
	}
	path := filepath.Join(root, "Fonts", "seguisym.ttf")
	if _, err := os.Stat(path); err != nil {
		t.Skip(err)
	}
	a, err := gioAcquireFontLease(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Release()
	b, err := gioAcquireFontLease(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release()
	if len(a.data) == 0 || &a.data[0] != &b.data[0] {
		t.Fatalf("second read returned a different view (%p vs %p)", &a.data[0], &b.data[0])
	}
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.data, disk) {
		t.Fatal("mapped bytes differ from the font file")
	}
	runtime.GC()
	if a.data[len(a.data)-1] != disk[len(disk)-1] {
		t.Fatal("leased view was invalidated by GC")
	}
}

func TestGioFontViewRingIsBounded(t *testing.T) {
	var cache gioFontViewCache
	dir := t.TempDir()
	paths := make([]string, gioFontViewSlots+3)
	for i := range paths {
		paths[i] = filepath.Join(dir, "font"+string(rune('a'+i))+".bin")
		data := bytes.Repeat([]byte{byte(i + 1)}, 4096+i)
		if err := os.WriteFile(paths[i], data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	leases := make([]*gioFontLease, 0, gioFontViewSlots+3)
	t.Cleanup(func() {
		for _, lease := range leases {
			lease.Release()
		}
		cache.mu.Lock()
		for i, view := range cache.slots {
			if view != nil {
				_ = gioUnmapView(view.data)
				cache.slots[i] = nil
			}
		}
		cache.mu.Unlock()
	})
	for i := range gioFontViewSlots {
		lease, err := cache.acquire(paths[i])
		if err != nil {
			t.Fatalf("acquire %d: %v", i, err)
		}
		leases = append(leases, lease)
		if cache.slots[i] == nil || cache.slots[i].path != paths[i] || cache.slots[i].refs != 1 {
			t.Fatalf("slot %d = %+v", i, cache.slots[i])
		}
	}
	// Every slot is pinned: the next distinct font must come from a heap copy.
	spill, err := cache.acquire(paths[gioFontViewSlots])
	if err != nil {
		t.Fatal(err)
	}
	if spill.release != nil {
		t.Fatal("all-pinned ring returned a cached mapping instead of a heap copy")
	}
	for i, view := range cache.slots {
		if view.path == paths[gioFontViewSlots] {
			t.Fatalf("spill path entered slot %d", i)
		}
	}
	spill.Release()
	// Releasing one lease allows the ring cursor to reuse and unmap that slot.
	leases[0].Release()
	leases[0].Release() // idempotent
	next, err := cache.acquire(paths[gioFontViewSlots+1])
	if err != nil {
		t.Fatal(err)
	}
	leases = append(leases, next)
	if len(cache.slots) != gioFontViewSlots {
		t.Fatalf("ring length = %d, want %d", len(cache.slots), gioFontViewSlots)
	}
	if cache.slots[0] == nil || cache.slots[0].path != paths[gioFontViewSlots+1] {
		t.Fatalf("slot 0 after eviction = %+v", cache.slots[0])
	}
	for i, view := range cache.slots {
		if view != nil && view.path == paths[0] {
			t.Fatalf("evicted path still in slot %d", i)
		}
	}
}

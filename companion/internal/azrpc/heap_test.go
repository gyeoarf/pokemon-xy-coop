package azrpc

import (
	"errors"
	"testing"
)

func TestMapHeapLargest(t *testing.T) {
	f, c := guardFake(t)
	if _, err := c.MapHeapLargest(); !errors.Is(err, ErrHeapUnknown) {
		t.Fatalf("sans tas : %v", err)
	}
	f.mu.Lock()
	f.w32(mapHeap, heapMagic)
	f.w32(mapHeap+0x18, 0x144F027C)
	f.w32(mapHeap+0x1C, 0x158401D8)
	f.w32(mapHeap+heapFreeHead, 0x15000000)
	f.w16(0x15000000, blockFree)
	f.w32(0x15000004, 220<<10)
	f.w32(0x1500000C, 0x15100000)
	f.w16(0x15100000, blockFree)
	f.w32(0x15100004, 2733<<10)
	f.mu.Unlock()
	if n, err := c.MapHeapLargest(); err != nil || n != 2733<<10 {
		t.Fatalf("plus grand bloc : %d %v", n, err)
	}
	f.mu.Lock()
	f.w16(0x15100000, 0x5544) // bloc utilisé dans la liste des libres : liste incohérente
	f.mu.Unlock()
	if _, err := c.MapHeapLargest(); !errors.Is(err, ErrHeapUnknown) {
		t.Fatalf("liste incohérente acceptée : %v", err)
	}
}

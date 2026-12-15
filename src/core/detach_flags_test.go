package qrtx

import "testing"

// S1: the daemon on Windows gets a hidden console, never none at all.
func TestDetachFlags(t *testing.T) {
	if windowsDetachFlags&0x08000000 == 0 {
		t.Fatalf("detach flags %#x lack CREATE_NO_WINDOW", windowsDetachFlags)
	}
	if windowsDetachFlags&0x00000008 != 0 {
		t.Fatalf("detach flags %#x keep DETACHED_PROCESS, which leaves git children a window each", windowsDetachFlags)
	}
	if windowsDetachFlags&0x00000200 == 0 {
		t.Fatalf("detach flags %#x lack CREATE_NEW_PROCESS_GROUP", windowsDetachFlags)
	}
}

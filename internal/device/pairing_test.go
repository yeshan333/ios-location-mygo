package device

import "testing"

func TestParsePairPin(t *testing.T) {
	pin, ok := parsePairPin("  Enter this code on your device: 482910")
	if !ok || pin != "482910" {
		t.Fatalf("expected pin 482910, got %q ok=%v", pin, ok)
	}
	if _, ok := parsePairPin("Waiting for a device..."); ok {
		t.Fatal("expected non-pin line not to match")
	}
}

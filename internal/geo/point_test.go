package geo

import "testing"

func TestValidateCoords(t *testing.T) {
	if err := Validate(34.0537, -118.2428); err != nil {
		t.Fatalf("expected valid coords, got %v", err)
	}
	if err := Validate(91, 0); err == nil {
		t.Fatal("expected error for lat > 90")
	}
	if err := Validate(0, -181); err == nil {
		t.Fatal("expected error for lng < -180")
	}
}

func TestParseCoordQuery(t *testing.T) {
	lat, lng, ok := Parse("35.65858, 139.74543")
	if !ok || lat != 35.65858 || lng != 139.74543 {
		t.Fatalf("unexpected parse result: %v %v %v", lat, lng, ok)
	}
	lat, lng, ok = Parse("34.0537 -118.2428")
	if !ok || lat != 34.0537 || lng != -118.2428 {
		t.Fatalf("unexpected space-separated parse: %v %v %v", lat, lng, ok)
	}
	if _, _, ok := Parse("Tokyo Tower"); ok {
		t.Fatal("expected non-coordinate text not to match")
	}
}

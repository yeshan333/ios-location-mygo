package geo

import "testing"

func TestGCJAndMercatorRoundtrip(t *testing.T) {
	// Overseas coordinates remain unchanged.
	glat, glng := WGSToGCJ(34.0537, -118.2428)
	if glat != 34.0537 || glng != -118.2428 {
		t.Fatalf("expected overseas coords unchanged, got %v, %v", glat, glng)
	}
	// Beijing coordinates offset and roundtrip within 1e-4 deg.
	glat, glng = WGSToGCJ(39.90872, 116.39748)
	if glat == 39.90872 {
		t.Fatal("expected GCJ-02 offset in Beijing")
	}
	wlat, wlng := GCJToWGS(glat, glng)
	if diff := wlat - 39.90872; diff < -1e-4 || diff > 1e-4 {
		t.Fatalf("unexpected GCJ roundtrip lat: %v", wlat)
	}
	if diff := wlng - 116.39748; diff < -1e-4 || diff > 1e-4 {
		t.Fatalf("unexpected GCJ roundtrip lng: %v", wlng)
	}
	// Web Mercator projection roundtrip.
	x, y := WorldPixels(34.0536923, -118.2427676, 13)
	rlat, rlng := FromWorldPixels(x, y, 13)
	if diff := rlat - 34.0536923; diff < -1e-6 || diff > 1e-6 {
		t.Fatalf("unexpected mercator lat: %v", rlat)
	}
	if diff := rlng - (-118.2427676); diff < -1e-6 || diff > 1e-6 {
		t.Fatalf("unexpected mercator lng: %v", rlng)
	}
}

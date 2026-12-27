package device

import "testing"

func TestMergeDevices(t *testing.T) {
	usbmux := []usbmuxEntry{
		{
			UniqueDeviceID: "UDID-1",
			DeviceName:     "Test iPhone",
			ProductType:    "iPhone18,2",
			ProductVersion: "27.2.1",
			ConnectionType: "Network",
		},
	}
	devctl := []devicectlEntry{
		{
			UDID:      "UDID-1",
			Name:      "Test iPhone",
			Model:     "iPhone 17 Pro Max",
			OSVersion: "27.2.1",
			Connected: false,
		},
		{
			UDID:      "UDID-2",
			Name:      "Offline iPhone",
			Connected: false,
		},
	}
	devs := mergeDevices(usbmux, devctl, nil)
	if len(devs) != 1 {
		t.Fatalf("expected 1 active device, got %d", len(devs))
	}
	if devs[0].Transport != "wifi" || devs[0].Model != "iPhone 17 Pro Max" || !devs[0].CanUserspace || devs[0].CanDevicectl {
		t.Fatalf("unexpected merged device: %+v", devs[0])
	}

	// RemotePairing Wi-Fi device discovered even when usbmux is empty.
	remoteOnly := mergeDevices(nil, devctl, []remoteWifiEntry{{Address: "192.0.2.10", Port: 49152, Identifier: "UDID-1"}})
	if len(remoteOnly) != 1 || !remoteOnly[0].CanRemotePairing || remoteOnly[0].Name != "Test iPhone" || remoteOnly[0].Transport != "wifi" {
		t.Fatalf("unexpected remote-only merged device: %+v", remoteOnly)
	}
}

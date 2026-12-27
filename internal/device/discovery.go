package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

// ListDevices discovers iOS devices via pymobiledevice3 remote browse (iOS 17+/27+
// RemotePairing over Wi-Fi, independent of usbmuxd), pymobiledevice3 usbmux, and
// Xcode's xcrun devicectl.
func (s *Service) ListDevices(ctx context.Context) ([]Device, error) {
	var (
		wg         sync.WaitGroup
		usbmuxDevs []usbmuxEntry
		devCtlDevs []devicectlEntry
		remoteDevs []remoteWifiEntry
		usbmuxErr  error
		devCtlErr  error
		remoteErr  error
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		usbmuxDevs, usbmuxErr = s.queryUsbmux(ctx)
	}()
	go func() {
		defer wg.Done()
		devCtlDevs, devCtlErr = s.queryDevicectl(ctx)
	}()
	go func() {
		defer wg.Done()
		remoteDevs, remoteErr = s.queryRemoteBrowse(ctx)
	}()
	wg.Wait()

	merged := mergeDevices(usbmuxDevs, devCtlDevs, remoteDevs)

	s.mu.Lock()
	s.devices = make(map[string]Device, len(merged))
	for _, d := range merged {
		s.devices[d.UDID] = d
	}
	if usbmuxErr != nil {
		s.appendLogLocked(locales.LogUsbmuxErr(usbmuxErr.Error()))
	}
	if remoteErr != nil {
		s.appendLogLocked(locales.LogRemoteErr(remoteErr.Error()))
	}
	if devCtlErr != nil {
		s.appendLogLocked(locales.LogDevicectlErr(devCtlErr.Error()))
	}
	s.appendLogLocked(locales.LogScanDone(strconv.Itoa(len(merged)), strconv.Itoa(len(remoteDevs)), strconv.Itoa(len(usbmuxDevs))))
	s.mu.Unlock()
	s.notifyChange()

	if len(merged) == 0 && usbmuxErr != nil && devCtlErr != nil && remoteErr != nil {
		return []Device{}, errors.New(locales.ErrToolMissing(usbmuxErr.Error()))
	}
	return merged, nil
}

type usbmuxEntry struct {
	Identifier     string `json:"Identifier"`
	UniqueDeviceID string `json:"UniqueDeviceID"`
	DeviceName     string `json:"DeviceName"`
	ProductType    string `json:"ProductType"`
	ProductVersion string `json:"ProductVersion"`
	ConnectionType string `json:"ConnectionType"` // "USB" or "Network"
}

type devicectlEntry struct {
	UDID      string
	Name      string
	Model     string
	OSVersion string
	Connected bool
	Transport string
}

func (s *Service) queryUsbmux(ctx context.Context) ([]usbmuxEntry, error) {
	bin, prefixArgs, err := findPymobiledevice3()
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	args := append(prefixArgs, "usbmux", "list")
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = augmentedEnv()
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("%v: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	// Strip any leading non-JSON text (e.g. uvx/log prefix).
	idx := strings.IndexByte(string(out), '[')
	if idx > 0 {
		out = out[idx:]
	}
	var entries []usbmuxEntry
	if err := json.Unmarshal(out, &entries); err != nil {
		return nil, errors.New(locales.ErrParseUsbmux(err.Error()))
	}
	return entries, nil
}

func (s *Service) queryDevicectl(ctx context.Context) ([]devicectlEntry, error) {
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "/usr/bin/xcrun", "devicectl", "list", "devices", "--json-output", "-")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var payload struct {
		Result struct {
			Devices []struct {
				ConnectionProperties struct {
					TransportType string `json:"transportType"`
					TunnelState   string `json:"tunnelState"`
					PairingState  string `json:"pairingState"`
				} `json:"connectionProperties"`
				DeviceProperties struct {
					Name            string `json:"name"`
					OSVersionNumber string `json:"osVersionNumber"`
				} `json:"deviceProperties"`
				HardwareProperties struct {
					UDID          string `json:"udid"`
					MarketingName string `json:"marketingName"`
					Reality       string `json:"reality"`
				} `json:"hardwareProperties"`
			} `json:"devices"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil, err
	}
	var res []devicectlEntry
	for _, d := range payload.Result.Devices {
		if d.HardwareProperties.Reality != "physical" || d.HardwareProperties.UDID == "" {
			continue
		}
		connected := d.ConnectionProperties.TunnelState == "connected" ||
			d.ConnectionProperties.TransportType == "wired" ||
			d.ConnectionProperties.TransportType == "localNetwork"
		res = append(res, devicectlEntry{
			UDID:      d.HardwareProperties.UDID,
			Name:      d.DeviceProperties.Name,
			Model:     d.HardwareProperties.MarketingName,
			OSVersion: d.DeviceProperties.OSVersionNumber,
			Connected: connected,
			Transport: d.ConnectionProperties.TransportType,
		})
	}
	return res, nil
}

type remoteWifiEntry struct {
	Address    string `json:"address"`
	Port       int    `json:"port"`
	Identifier string `json:"identifier"`
}

func (s *Service) queryRemoteBrowse(ctx context.Context) ([]remoteWifiEntry, error) {
	bin, prefixArgs, err := findPymobiledevice3()
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	args := append(prefixArgs, "remote", "browse", "--no-native", "--timeout", "2")
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = augmentedEnv()
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("%v: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	idx := strings.IndexByte(string(out), '{')
	if idx > 0 {
		out = out[idx:]
	}
	var payload struct {
		Wifi []remoteWifiEntry `json:"wifi"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil, errors.New(locales.ErrParseRemoteBrowse(err.Error()))
	}
	return payload.Wifi, nil
}

func mergeDevices(usbmux []usbmuxEntry, devctl []devicectlEntry, remoteWifi []remoteWifiEntry) []Device {
	byUDID := make(map[string]*Device)
	hasUSB := make(map[string]bool)
	hasWiFi := make(map[string]bool)

	for _, u := range usbmux {
		udid := u.UniqueDeviceID
		if udid == "" {
			udid = u.Identifier
		}
		if udid == "" {
			continue
		}
		d, exists := byUDID[udid]
		if !exists {
			d = &Device{
				UDID:      udid,
				Name:      u.DeviceName,
				Model:     u.ProductType,
				OSVersion: u.ProductVersion,
			}
			byUDID[udid] = d
		}
		d.CanUserspace = true
		if strings.EqualFold(u.ConnectionType, "Network") {
			hasWiFi[udid] = true
		} else {
			hasUSB[udid] = true
		}
	}

	// Merge iOS 17+/27+ Wi-Fi RemotePairing devices (work even when usbmuxd is empty).
	for _, rw := range remoteWifi {
		if rw.Identifier == "" {
			continue
		}
		d, exists := byUDID[rw.Identifier]
		if !exists {
			d = &Device{
				UDID: rw.Identifier,
			}
			byUDID[rw.Identifier] = d
		}
		d.CanRemotePairing = true
		d.RemoteIdentifier = rw.Identifier
		hasWiFi[rw.Identifier] = true
	}

	for _, dc := range devctl {
		d, exists := byUDID[dc.UDID]
		if !exists {
			if !dc.Connected {
				continue
			}
			d = &Device{
				UDID:      dc.UDID,
				Name:      dc.Name,
				Model:     dc.Model,
				OSVersion: dc.OSVersion,
			}
			byUDID[dc.UDID] = d
		} else {
			if dc.Name != "" && d.Name == "" {
				d.Name = dc.Name
			}
			if dc.Model != "" {
				d.Model = dc.Model
			}
			if dc.OSVersion != "" {
				d.OSVersion = dc.OSVersion
			}
		}
		if dc.Connected {
			d.CanDevicectl = true
			if dc.Transport == "wired" {
				hasUSB[dc.UDID] = true
			} else if dc.Transport == "localNetwork" {
				hasWiFi[dc.UDID] = true
			}
		}
	}

	out := make([]Device, 0, len(byUDID))
	for udid, d := range byUDID {
		switch {
		case hasUSB[udid] && hasWiFi[udid]:
			d.Transport = "usb+wifi"
		case hasWiFi[udid]:
			d.Transport = "wifi"
		default:
			d.Transport = "usb"
		}
		if d.Name == "" {
			d.Name = udid
		}
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

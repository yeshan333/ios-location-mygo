package device

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

// SetLocation applies the requested WGS-84 coordinate to the selected iOS device.
func (s *Service) SetLocation(ctx context.Context, req Request) (State, error) {
	if err := geo.Validate(req.Latitude, req.Longitude); err != nil {
		return s.GetState(), err
	}
	udid := strings.TrimSpace(req.UDID)
	if udid == "" {
		devs, _ := s.ListDevices(ctx)
		if len(devs) == 0 {
			return s.GetState(), errors.New(locales.ErrNoDevice())
		}
		udid = devs[0].UDID
	}

	// Ensure we know device capabilities.
	s.mu.Lock()
	dev, ok := s.devices[udid]
	s.mu.Unlock()
	if !ok {
		_, _ = s.ListDevices(ctx)
		s.mu.Lock()
		dev = s.devices[udid]
		s.mu.Unlock()
	}

	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = fmt.Sprintf("%.5f, %.5f", req.Latitude, req.Longitude)
	}

	// Stop any running background simulation process first.
	wasRunning := s.stopActiveProcess()

	s.mu.Lock()
	s.state.Busy = true
	s.state.Error = ""
	s.state.Message = locales.StatusSyncing()
	s.appendLogLocked(locales.LogPrepSet(label, fmt.Sprintf("%.6f", req.Latitude), fmt.Sprintf("%.6f", req.Longitude)))
	s.mu.Unlock()
	s.notifyChange()

	// Give iOS a brief moment to tear down the previous RemotePairing tunnel slot.
	if wasRunning && dev.CanRemotePairing {
		time.Sleep(1500 * time.Millisecond)
	}

	// Prefer native xcrun devicectl when wired & connected (instant, no daemon needed).
	if dev.CanDevicectl {
		if err := s.runDevicectlSet(ctx, udid, req.Latitude, req.Longitude); err == nil {
			s.mu.Lock()
			s.state.Busy = false
			s.state.Active = true
			s.state.UDID = udid
			s.state.Latitude = req.Latitude
			s.state.Longitude = req.Longitude
			s.state.Label = label
			s.state.Method = "devicectl"
			s.state.Error = ""
			s.state.Message = locales.StatusActiveDevicectl()
			s.appendLogLocked(locales.LogDevicectlOk())
			st := s.cloneStateLocked()
			s.mu.Unlock()
			s.notifyChange()
			return st, nil
		} else {
			s.mu.Lock()
			s.appendLogLocked(locales.LogDevicectlFallback(err.Error()))
			s.mu.Unlock()
		}
	}

	// Use pymobiledevice3: prefer --remotepairing (direct Wi-Fi Bonjour, no usbmuxd!)
	// when paired via remote pair-host, else --userspace via usbmux.
	useRemotePairing := dev.CanRemotePairing
	targetID := udid
	if useRemotePairing && dev.RemoteIdentifier != "" {
		targetID = dev.RemoteIdentifier
	}
	err := s.startPymobiledevice3Set(udid, targetID, useRemotePairing, req.Latitude, req.Longitude, label)
	if err != nil && useRemotePairing && strings.Contains(err.Error(), "RemotePairing") {
		time.Sleep(2 * time.Second)
		err = s.startPymobiledevice3Set(udid, targetID, true, req.Latitude, req.Longitude, label)
	}
	if err != nil {
		s.mu.Lock()
		s.state.Busy = false
		s.state.Active = false
		s.state.Error = err.Error()
		s.state.Message = locales.StatusSetFailed()
		s.appendLogLocked(locales.LogSetFailed(err.Error()))
		st := s.cloneStateLocked()
		s.mu.Unlock()
		s.notifyChange()
		return st, err
	}

	return s.GetState(), nil
}

// ClearLocation restores the real GPS location on the device.
func (s *Service) ClearLocation(ctx context.Context, udid string) (State, error) {
	s.mu.Lock()
	if strings.TrimSpace(udid) == "" {
		udid = s.state.UDID
	}
	dev := s.devices[udid]
	s.state.Busy = true
	s.state.Error = ""
	s.state.Message = locales.StatusClearing()
	s.appendLogLocked(locales.LogClearing())
	s.mu.Unlock()
	s.notifyChange()

	wasRunning := s.stopActiveProcess()

	// Give iOS time to release the single RemotePairing tunnel before reconnecting for clear.
	if wasRunning && dev.CanRemotePairing {
		time.Sleep(1500 * time.Millisecond)
	}

	var clearErr error
	if udid != "" {
		if dev.CanDevicectl {
			clearErr = s.runDevicectlClear(ctx, udid)
		}
		if !dev.CanDevicectl || clearErr != nil {
			targetID := udid
			if dev.CanRemotePairing && dev.RemoteIdentifier != "" {
				targetID = dev.RemoteIdentifier
			}
			clearErr = s.runPymobiledevice3Clear(ctx, targetID, dev.CanRemotePairing)
			// Retry once if iOS RemotePairing was still releasing the previous session.
			if clearErr != nil && dev.CanRemotePairing && strings.Contains(clearErr.Error(), "RemotePairing") {
				time.Sleep(2 * time.Second)
				clearErr = s.runPymobiledevice3Clear(ctx, targetID, true)
			}
		}
	}

	s.mu.Lock()
	s.state.Busy = false
	s.state.Active = false
	s.state.Label = ""
	s.state.Method = ""
	if clearErr != nil {
		s.state.Error = clearErr.Error()
		s.state.Message = locales.StatusClearWithError(clearErr.Error())
		s.appendLogLocked(locales.LogClearErr(clearErr.Error()))
	} else {
		s.state.Error = ""
		s.state.Message = locales.StatusCleared()
		s.appendLogLocked(locales.LogCleared())
	}
	st := s.cloneStateLocked()
	s.mu.Unlock()
	s.notifyChange()
	return st, clearErr
}

func (s *Service) runDevicectlSet(ctx context.Context, udid string, lat, lng float64) error {
	cctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "/usr/bin/xcrun", "devicectl", "device", "simulate", "location", "coordinate",
		"--device", udid,
		fmt.Sprintf("--latitude=%.7f", lat),
		fmt.Sprintf("--longitude=%.7f", lng),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (s *Service) runDevicectlClear(ctx context.Context, udid string) error {
	cctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "/usr/bin/xcrun", "devicectl", "device", "simulate", "location", "clear", "--device", udid)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

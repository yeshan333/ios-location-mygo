// Package device discovers iOS devices and owns simulation and pairing subprocesses.
package device

import (
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Device represents a connected iOS device discovered over Wi-Fi or USB.
type Device struct {
	UDID             string `json:"udid"`
	Name             string `json:"name"`
	Model            string `json:"model"`
	OSVersion        string `json:"osVersion"`
	Transport        string `json:"transport"` // "wifi", "usb", "usb+wifi"
	CanDevicectl     bool   `json:"canDevicectl"`
	CanRemotePairing bool   `json:"canRemotePairing"`
	RemoteIdentifier string `json:"remoteIdentifier,omitempty"`
	CanUserspace     bool   `json:"canUserspace"`
}

// PairingState describes an active iOS 27+ Wi-Fi remote pair-host session.
type PairingState struct {
	Active     bool   `json:"active"`
	HostName   string `json:"hostName,omitempty"`
	PIN        string `json:"pin,omitempty"`
	Status     string `json:"status"` // "idle", "waiting", "pin", "paired", "error"
	DeviceName string `json:"deviceName,omitempty"`
	DeviceUDID string `json:"deviceUdid,omitempty"`
	Message    string `json:"message,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Request is the input for setting a simulated GPS coordinate.
type Request struct {
	UDID      string  `json:"udid"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Label     string  `json:"label,omitempty"`
}

// State describes the active location simulation session.
type State struct {
	Active    bool     `json:"active"`
	Busy      bool     `json:"busy"`
	UDID      string   `json:"udid,omitempty"`
	Latitude  float64  `json:"latitude,omitempty"`
	Longitude float64  `json:"longitude,omitempty"`
	Label     string   `json:"label,omitempty"`
	Method    string   `json:"method,omitempty"` // "devicectl" or "pymobiledevice3"
	Message   string   `json:"message,omitempty"`
	Error     string   `json:"error,omitempty"`
	Logs      []string `json:"logs"`
}

// Service manages one location session and one Wi-Fi pairing session.
// Callbacks are invoked outside the mutex and may run on a worker goroutine.
type Service struct {
	mu         sync.Mutex
	onChange   func()
	state      State
	active     *exec.Cmd
	activeDone chan struct{}
	activeID   uint64
	pairState  PairingState
	pairCmd    *exec.Cmd
	pairDone   chan struct{}
	pairID     uint64
	devices    map[string]Device
}

func (s *Service) SetOnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

func (s *Service) notifyChange() {
	s.mu.Lock()
	fn := s.onChange
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func New() *Service {
	return &Service{
		state:     State{Logs: []string{}},
		pairState: PairingState{Status: "idle"},
		devices:   make(map[string]Device),
	}
}

// GetState returns the current simulation state and recent logs.
func (s *Service) GetState() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cloneStateLocked()
}

func (s *Service) cloneStateLocked() State {
	cp := s.state
	cp.Logs = append([]string(nil), s.state.Logs...)
	return cp
}

func (s *Service) appendLogLocked(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	ts := time.Now().Format("15:04:05")
	s.state.Logs = append(s.state.Logs, fmt.Sprintf("[%s] %s", ts, line))
	if len(s.state.Logs) > 80 {
		s.state.Logs = s.state.Logs[len(s.state.Logs)-80:]
	}
}

// Shutdown terminates any active background processes before app exit.
func (s *Service) Shutdown() {
	s.stopActiveProcess()
	s.StopWifiPairing()
}

func (s *Service) stopActiveProcess() bool {
	s.mu.Lock()
	cmd := s.active
	done := s.activeDone
	s.active = nil
	s.activeDone = nil
	s.activeID++
	s.mu.Unlock()

	if cmd == nil || cmd.Process == nil {
		return false
	}
	_ = cmd.Process.Signal(syscall.SIGINT)
	if done != nil {
		select {
		case <-done:
		case <-time.After(2500 * time.Millisecond):
			_ = cmd.Process.Kill()
			select {
			case <-done:
			case <-time.After(1 * time.Second):
			}
		}
	} else {
		_ = cmd.Process.Kill()
	}
	return true
}

package device

import (
	"bufio"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

var pairPinRe = regexp.MustCompile(`Enter this code on your device:\s*(\d{6})`)

func parsePairPin(line string) (string, bool) {
	m := pairPinRe.FindStringSubmatch(line)
	if len(m) == 2 {
		return m[1], true
	}
	return "", false
}

// GetPairingState returns the current Wi-Fi pairing session state.
func (s *Service) GetPairingState() PairingState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pairState
}

// StopWifiPairing stops any active remote pair-host session.
func (s *Service) StopWifiPairing() PairingState {
	s.mu.Lock()
	cmd := s.pairCmd
	done := s.pairDone
	s.pairCmd = nil
	s.pairDone = nil
	s.pairID++
	s.pairState = PairingState{Status: "idle"}
	ps := s.pairState
	s.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGINT)
		if done != nil {
			select {
			case <-done:
			case <-time.After(1500 * time.Millisecond):
				_ = cmd.Process.Kill()
				select {
				case <-done:
				case <-time.After(1 * time.Second):
				}
			}
		} else {
			_ = cmd.Process.Kill()
		}
	}
	s.notifyChange()
	return ps
}

// StartWifiPairing starts `pymobiledevice3 remote pair-host` so an iOS 27+
// device can pair over Wi-Fi from Settings > Developer > Paired Macs.
func (s *Service) StartWifiPairing(hostName string) (PairingState, error) {
	s.StopWifiPairing()

	bin, prefixArgs, err := findPymobiledevice3()
	if err != nil {
		return PairingState{Status: "error", Error: err.Error()}, err
	}
	hostName = strings.TrimSpace(hostName)
	if hostName == "" {
		hostName = "MacBook-Location"
	}
	args := append(prefixArgs, "remote", "pair-host", "--name", hostName, "--timeout", "300")
	cmd := exec.Command(bin, args...)
	cmd.Env = augmentedEnv()

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return PairingState{Status: "error", Error: err.Error()}, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return PairingState{Status: "error", Error: err.Error()}, err
	}
	if err := cmd.Start(); err != nil {
		return PairingState{Status: "error", Error: err.Error()}, err
	}

	pairDone := make(chan struct{})
	s.mu.Lock()
	s.pairCmd = cmd
	s.pairDone = pairDone
	s.pairID++
	myID := s.pairID
	s.pairState = PairingState{
		Active:   true,
		HostName: hostName,
		Status:   "waiting",
		Message:  locales.PairWaiting(hostName),
	}
	ps := s.pairState
	s.appendLogLocked(locales.LogPairStarted(hostName))
	s.mu.Unlock()
	s.notifyChange()

	readPipe := func(r io.Reader) {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			s.mu.Lock()
			if s.pairID != myID {
				s.mu.Unlock()
				return
			}
			s.appendLogLocked("[pair] " + line)

			if pin, ok := parsePairPin(line); ok {
				s.pairState.PIN = pin
				s.pairState.Status = "pin"
				s.pairState.Message = locales.PairEnterPin()
			} else if strings.HasPrefix(line, "name:") {
				s.pairState.DeviceName = strings.TrimSpace(strings.TrimPrefix(line, "name:"))
			} else if strings.HasPrefix(line, "udid:") {
				s.pairState.DeviceUDID = strings.TrimSpace(strings.TrimPrefix(line, "udid:"))
			} else if strings.Contains(line, "Pairing record written to") {
				s.pairState.Status = "paired"
				s.pairState.Active = false
				s.pairState.Message = locales.PairSuccess()
			}
			s.mu.Unlock()
			s.notifyChange()
		}
	}

	go readPipe(stdout)
	go readPipe(stderr)

	go func() {
		waitErr := cmd.Wait()
		close(pairDone)
		s.mu.Lock()
		if s.pairID != myID {
			s.mu.Unlock()
			return
		}
		s.pairCmd = nil
		s.pairDone = nil
		s.pairState.Active = false
		if s.pairState.Status != "paired" {
			s.pairState.Status = "error"
			if waitErr != nil {
				s.pairState.Error = locales.ErrPairTimeout()
			} else {
				s.pairState.Error = locales.ErrPairExited()
			}
		}
		s.mu.Unlock()
		s.notifyChange()
	}()

	return ps, nil
}

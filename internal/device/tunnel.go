package device

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

func (s *Service) startPymobiledevice3Set(udid, targetID string, useRemotePairing bool, lat, lng float64, label string) error {
	bin, prefixArgs, err := findPymobiledevice3()
	if err != nil {
		return err
	}
	modeFlag := "--userspace"
	methodName := "pymobiledevice3"
	msgText := locales.StatusActiveUserspace()
	if useRemotePairing {
		modeFlag = "--remotepairing"
		methodName = "remotepairing"
		msgText = locales.StatusActiveRemotePairing()
	}
	args := append(prefixArgs,
		"developer", "dvt", "simulate-location", "set",
		modeFlag,
		"--udid", targetID,
		"--",
		strconv.FormatFloat(lat, 'f', 7, 64),
		strconv.FormatFloat(lng, 'f', 7, 64),
	)

	cmd := exec.Command(bin, args...)
	cmd.Env = augmentedEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return errors.New(locales.ErrStartFailed(err.Error()))
	}

	doneCh := make(chan struct{})
	s.mu.Lock()
	s.active = cmd
	s.activeDone = doneCh
	s.activeID++
	myID := s.activeID
	s.mu.Unlock()

	readyCh := make(chan struct{}, 1)
	errCh := make(chan error, 1)
	var outBuf sync.Mutex
	var lastLines []string

	readPipe := func(r io.Reader) {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			outBuf.Lock()
			lastLines = append(lastLines, line)
			if len(lastLines) > 10 {
				lastLines = lastLines[len(lastLines)-10:]
			}
			outBuf.Unlock()

			s.mu.Lock()
			if s.activeID == myID {
				s.appendLogLocked(line)
			}
			s.mu.Unlock()

			if strings.Contains(line, "Press Ctrl+C") || strings.Contains(line, "SIGINT") {
				select {
				case readyCh <- struct{}{}:
				default:
				}
			}
		}
	}

	go readPipe(stdout)
	go readPipe(stderr)

	go func() {
		waitErr := cmd.Wait()
		close(doneCh)
		select {
		case errCh <- waitErr:
		default:
		}
		s.mu.Lock()
		if s.activeID == myID {
			s.active = nil
			s.activeDone = nil
			if s.state.Active {
				s.state.Active = false
				s.state.Message = locales.StatusDisconnected()
				if waitErr != nil {
					s.appendLogLocked(locales.LogSessionExited(waitErr.Error()))
				} else {
					s.appendLogLocked(locales.LogSessionEnded())
				}
				s.mu.Unlock()
				s.notifyChange()
				return
			}
		}
		s.mu.Unlock()
	}()

	select {
	case <-readyCh:
		s.mu.Lock()
		if s.activeID == myID {
			s.state.Busy = false
			s.state.Active = true
			s.state.UDID = udid
			s.state.Latitude = lat
			s.state.Longitude = lng
			s.state.Label = label
			s.state.Method = methodName
			s.state.Error = ""
			s.state.Message = msgText
			s.mu.Unlock()
			s.notifyChange()
			return nil
		}
		s.mu.Unlock()
		return nil

	case waitErr := <-errCh:
		outBuf.Lock()
		detail := strings.Join(lastLines, " | ")
		outBuf.Unlock()
		if detail != "" {
			return errors.New(detail)
		}
		if waitErr != nil {
			return waitErr
		}
		return errors.New(locales.ErrExitedEarly())

	case <-time.After(20 * time.Second):
		s.stopActiveProcess()
		return errors.New(locales.ErrConnectTimeout())
	}
}

func (s *Service) runPymobiledevice3Clear(ctx context.Context, targetID string, useRemotePairing bool) error {
	bin, prefixArgs, err := findPymobiledevice3()
	if err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	modeFlag := "--userspace"
	if useRemotePairing {
		modeFlag = "--remotepairing"
	}
	args := append(prefixArgs, "developer", "dvt", "simulate-location", "clear", modeFlag, "--udid", targetID)
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = augmentedEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}

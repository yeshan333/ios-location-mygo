// Package maps owns map networking, geocoding, tile lifetimes and viewport projection.
package maps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/netproxy"

	"github.com/yeshan333/ios-location-mygo/internal/atomicfile"
	"github.com/yeshan333/ios-location-mygo/internal/keychain"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

const (
	ProxyAuto        = "auto"
	ProxyManual      = "manual"
	ProxyDirect      = "direct"
	defaultNominatim = "https://nominatim.openstreetmap.org"
)

var (
	ErrInvalidProxy = errors.New("invalid proxy settings")
	errProxySave    = errors.New("cannot save proxy settings")
	errBadResponse  = errors.New("invalid geocoder response")
	errInvalidKey   = errors.New("invalid MapTiler key")
	ErrKeychain     = errors.New("keychain unavailable")
)

type ProxySettings struct {
	Mode         string `json:"mode"`
	Address      string `json:"address,omitempty"`
	SingleSearch bool   `json:"singleSearch,omitempty"`
}

func (p ProxySettings) normalized() (ProxySettings, error) {
	switch p.Mode {
	case ProxyAuto, ProxyDirect:
		return ProxySettings{Mode: p.Mode, SingleSearch: p.SingleSearch}, nil
	case ProxyManual:
		addr := strings.TrimSpace(p.Address)
		if !strings.Contains(addr, "://") {
			addr = "http://" + addr
		}
		u, err := url.Parse(addr)
		// This is a proxy endpoint, not a request URL. Never persist credentials.
		if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(addr, "?#") ||
			(u.Path != "" && u.Path != "/") || u.RawPath != "" {
			return ProxySettings{}, ErrInvalidProxy
		}
		switch u.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return ProxySettings{}, ErrInvalidProxy
		}
		host, port, err := net.SplitHostPort(u.Host)
		n, portErr := strconv.ParseUint(port, 10, 16)
		if err != nil || portErr != nil || n == 0 || host == "" {
			return ProxySettings{}, ErrInvalidProxy
		}
		u.Path = ""
		return ProxySettings{Mode: ProxyManual, Address: u.String(), SingleSearch: p.SingleSearch}, nil
	default:
		return ProxySettings{}, ErrInvalidProxy
	}
}

// Only normalized settings are used to route requests. A failed manual proxy
// must not send the query directly or through a different proxy.
func (p ProxySettings) proxyFor(req *http.Request) (*url.URL, error) {
	switch p.Mode {
	case ProxyAuto:
		return netproxy.Proxy(req)
	case ProxyManual:
		return url.Parse(p.Address)
	case ProxyDirect:
		return nil, nil
	default:
		return nil, ErrInvalidProxy
	}
}

// Network is private to search and map tiles. It never changes the process
// environment or the device discovery and pairing subprocesses.
type Network struct {
	userAgent string
	client    *http.Client
	settings  atomic.Pointer[ProxySettings]
	path      string
	baseURL   string
	photonURL string
	osmURL    string
	key       atomic.Pointer[string]
	secrets   keychain.Store

	// Search, address lookup and connection checks share the Nominatim limit.
	mu       sync.Mutex
	nextCall time.Time
}

// Options provides per-application network dependencies. A nil transport
// uses the proxy-aware map client. A custom transport owns its own routing.
type Options struct {
	Version   string
	Secrets   keychain.Store
	Transport http.RoundTripper
	Timeout   time.Duration
}

func UserAgent(version string) string {
	if version == "" {
		version = "dev"
	}
	return "iOS-Location-MyGo/" + version + " (https://github.com/yeshan333/ios-location-mygo)"
}

func NewNetwork(opts Options) *Network {
	n := &Network{
		baseURL:   strings.TrimRight(os.Getenv("IOS_LOCATION_NOMINATIM_URL"), "/"),
		photonURL: strings.TrimRight(os.Getenv("IOS_LOCATION_PHOTON_URL"), "/"),
		osmURL:    strings.TrimRight(os.Getenv("IOS_LOCATION_OSM_URL"), "/"),
		secrets:   opts.Secrets,
		userAgent: UserAgent(opts.Version),
	}
	if n.baseURL == "" {
		n.baseURL = defaultNominatim
	}
	if n.osmURL == "" {
		n.osmURL = "https://tile.openstreetmap.org"
	}
	if n.photonURL == "" && n.baseURL == defaultNominatim {
		n.photonURL = "https://photon.komoot.io"
	}
	n.settings.Store(&ProxySettings{Mode: ProxyAuto})
	n.client = mapClient(func(req *http.Request) (*url.URL, error) {
		return n.settings.Load().proxyFor(req)
	})
	if opts.Transport != nil {
		n.client.Transport = opts.Transport
	}
	if opts.Timeout > 0 {
		n.client.Timeout = opts.Timeout
	}
	return n
}

func (n *Network) Settings() ProxySettings { return *n.settings.Load() }
func (n *Network) CustomSearchOnly() bool  { return n.baseURL != defaultNominatim && n.photonURL == "" }
func (n *Network) HasMapKey() bool         { return n.mapTilerKey() != "" }

func mapClient(proxy func(*http.Request) (*url.URL, error)) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = proxy
	return &http.Client{
		Transport: tr, Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || via[0].URL.Hostname() == "api.maptiler.com" {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

// Called once, after MyGo resolves PathUserData and before the first window.
func (n *Network) Load(dir string) {
	if dir == "" {
		return
	}
	n.path = filepath.Join(dir, "proxy.json")
	data, err := os.ReadFile(n.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var p ProxySettings
	if err == nil && json.Unmarshal(data, &p) == nil {
		if valid, err := p.normalized(); err == nil {
			n.settings.Store(&valid)
			return
		}
	}
	// Corrupt settings must not silently switch a manual proxy to direct.
	n.settings.Store(&ProxySettings{})
}

func (n *Network) SaveProxy(p ProxySettings) error {
	valid, err := p.normalized()
	if err != nil {
		return err
	}
	if n.path == "" {
		return errProxySave
	}
	data, err := json.Marshal(valid)
	if err != nil || atomicfile.Write(n.path, append(data, '\n')) != nil {
		return errProxySave
	}
	n.settings.Store(&valid)
	n.client.CloseIdleConnections()
	return nil
}

type serviceStatus int

func (s serviceStatus) Error() string { return fmt.Sprintf("HTTP %d", s) }

func (n *Network) getJSON(ctx context.Context, client *http.Client, path string, result any) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n.mu.Lock()
		delay := time.Until(n.nextCall)
		if delay <= 0 {
			n.nextCall = time.Now().Add(time.Second)
		}
		n.mu.Unlock()
		if delay <= 0 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return n.requestJSON(ctx, client, n.baseURL+path, result)
}

func (n *Network) requestJSON(ctx context.Context, client *http.Client, endpoint string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return errBadResponse
	}
	req.Header.Set("User-Agent", n.userAgent)
	resp, err := client.Do(req)
	if err != nil {
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			return requestErr.Err
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return serviceStatus(resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			return err
		}
		return errBadResponse
	}
	if len(data) > 1<<20 || json.Unmarshal(data, result) != nil {
		return errBadResponse
	}
	return nil
}

// Resolve against the search host, without a query. An explicit connection
// test uses exactly the displayed route, even if system settings change.
func (n *Network) InspectProxy(ctx context.Context, p ProxySettings, test bool) (string, error) {
	valid, err := p.normalized()
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.baseURL+"/search", nil)
	if err != nil {
		return "", err
	}
	proxy, err := valid.proxyFor(req)
	if err != nil {
		return "", err
	}
	route := ProxyDirect
	if proxy != nil {
		route = proxy.Scheme + "://" + proxy.Host // omit environment credentials
	}
	if !test {
		return route, nil
	}
	client := mapClient(http.ProxyURL(proxy))
	defer client.CloseIdleConnections()
	var result struct {
		Status *int `json:"status"`
	}
	if err := n.getJSON(ctx, client, "/status?format=json", &result); err != nil {
		return route, err
	}
	if result.Status == nil || *result.Status != 0 {
		return route, errBadResponse
	}
	return route, nil
}

// Never pass a raw *url.Error to the UI: it contains the full query URL.
func ErrorText(err error) string {
	var status serviceStatus
	var netErr net.Error
	switch {
	case errors.Is(err, ErrKeychain):
		return locales.KeychainError()
	case errors.Is(err, errInvalidKey):
		return locales.KeyInvalid()
	case errors.Is(err, ErrInvalidProxy):
		return locales.ProxyInvalid()
	case errors.Is(err, errProxySave):
		return locales.ProxySaveFailed()
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return locales.SearchTimeout()
	case errors.As(err, &status):
		if status == http.StatusTooManyRequests {
			return locales.SearchRateLimited()
		}
		return locales.SearchHTTPError(strconv.Itoa(int(status)))
	case errors.Is(err, errBadResponse):
		return locales.SearchBadResponse()
	default:
		return locales.SearchUnavailable()
	}
}

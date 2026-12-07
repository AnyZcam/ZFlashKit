package main

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"

	"zflashkit/internal/backend"
	"zflashkit/internal/hub"
)

// servers is the ZFlashKit server the app asks: the real one, or the
// simulator's while its window says so.
type servers struct {
	real, simulated backend.Server

	mu      sync.Mutex
	useReal bool
}

// use hands the server's part to the real server, or to the simulated one.
// It reports whether that changed which one is asked.
func (s *servers) use(real bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.real == nil || s.simulated == nil || s.useReal == real {
		return false
	}
	s.useReal = real
	return true
}

func (s *servers) pick() backend.Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.simulated == nil || (s.useReal && s.real != nil) {
		return s.real
	}
	return s.simulated
}

func (s *servers) DownloadOS(ctx context.Context, model string, progress func(percent int)) (string, error) {
	return s.pick().DownloadOS(ctx, model, progress)
}

func (s *servers) LatestRelease(ctx context.Context) (backend.Release, error) {
	return s.pick().LatestRelease(ctx)
}

// newHub returns the real server as the app reaches it, or why it cannot:
// what the app keeps of it is in the folder of its cache.
func newHub(cli string, logs *Log) (*hub.Client, error) {
	base, keys, err := hub.Settings()
	if err != nil {
		return nil, err
	}
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil, err
	}
	// The builds the app takes are those of its ZFlashCli; an app without
	// one goes by its own version, which is of the same line.
	if cli == "" {
		cli = mygo.App.Version()
	}
	return &hub.Client{
		Base: base, Keys: keys, Dir: filepath.Join(dir, "hub"),
		Version: cli, App: mygo.App.Version(),
		Log: logs.dim,
	}, nil
}

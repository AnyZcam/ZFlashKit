// Package zfccam is the camera on USB: the real backend.Camera. It talks
// to ZFlashCore by running zfc (package zfcli), one run per question or
// job, and puts what zfc says into the app's own words.
//
// Nothing stays open between runs. The camera is "connected" while its
// serial port is there and it answered the last time it was asked; a job is
// a run of zfc that this package waits for, and follows from outside when
// the cable is lost in the middle of it, since the camera then goes on.
package zfccam

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"zflashkit/internal/backend"
	"zflashkit/internal/zfcli"
)

// Camera is the camera on this computer's USB.
type Camera struct {
	client *zfcli.Client
	// version is the version of zfc, as "0.2.0": a ZFlashCore fits it when
	// it is of the same line.
	version string
	// unusable is why zfc cannot be run, or nil.
	unusable error
	trace    transcript

	// run is held by the one zfc that runs.
	run sync.Mutex

	mu   sync.Mutex
	subs []backend.CameraEvents
	info backend.CameraInfo
	// port is the camera's serial port, or "" while it is not on the
	// cable; arrived is closed, and made anew, each time the port changes.
	port    string
	arrived chan struct{}
	// watching ends the watch of the port, or is nil while the camera is
	// not enabled.
	watching context.CancelFunc
	// connecting numbers the attempts to read a camera that arrived, so
	// that one for a camera that left is given up.
	connecting int
	// job is the firmware job that runs, or nil.
	job *job
	// following is whether a job found running on the camera is being
	// followed.
	following bool
	// ending kills the zfc that runs, when the app quits.
	ending context.CancelFunc
}

// New returns the camera reached with the zfc at path, which is of that
// version. With unusable set, which says why there is no zfc to run, the
// camera can be seen arriving on USB and nothing more.
func New(path, version string, unusable error) *Camera {
	c := &Camera{version: version, unusable: unusable, arrived: make(chan struct{})}
	c.client = &zfcli.Client{Path: path, Trace: func(run *zfcli.Run) {
		c.trace.add(run)
		record(run)
	}}
	c.info.Link = backend.LinkDisconnected
	return c
}

// How long the app waits, and how often it looks.
const (
	portEvery    = time.Second
	followEvery  = 1500 * time.Millisecond
	retryFirst   = 1500 * time.Millisecond
	retryLater   = 4 * time.Second
	readTimeout  = 20 * time.Second
	listTimeout  = 60 * time.Second
	checkTimeout = 15 * time.Minute
	writeTimeout = 45 * time.Minute
	pushTimeout  = 20 * time.Minute
	flashTimeout = 60 * time.Minute
)

// Enable starts looking for the camera on USB, or stops: a camera that is
// not enabled is not there, and nothing is run for it.
func (c *Camera) Enable(on bool) {
	c.mu.Lock()
	if on == (c.watching != nil) {
		c.mu.Unlock()
		return
	}
	if !on {
		c.watching()
		c.watching = nil
		c.connecting++
		c.port = ""
		c.info = backend.CameraInfo{Link: backend.LinkDisconnected}
		c.wake()
		after := c.changed()
		c.mu.Unlock()
		after()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.watching = cancel
	c.mu.Unlock()
	go zfcli.Watch(ctx, portEvery, func(p zfcli.Port) { c.portChanged(ctx, p.Path) }, func(msg string) { c.note(msg, true) })
}

// wake tells those who wait for the port that it changed, with the lock
// held.
func (c *Camera) wake() {
	close(c.arrived)
	c.arrived = make(chan struct{})
}

// changed returns a function that tells the subscribers the state of the
// moment, with the lock held.
func (c *Camera) changed() func() {
	info := c.info
	if info.Busy != nil {
		busy := *info.Busy
		info.Busy = &busy
	}
	subs := append([]backend.CameraEvents{}, c.subs...)
	return func() {
		for _, s := range subs {
			if s.Changed != nil {
				s.Changed(info)
			}
		}
	}
}

// note says something of the backend's own to the subscribers.
func (c *Camera) note(message string, warn bool) {
	c.mu.Lock()
	subs := append([]backend.CameraEvents{}, c.subs...)
	c.mu.Unlock()
	for _, s := range subs {
		if s.Note != nil {
			s.Note(message, warn)
		}
	}
}

// said passes on what ZFlashCore wrote.
func (c *Camera) said(text string) {
	lines := condense(zfcli.Lines(text))
	if len(lines) == 0 {
		return
	}
	c.mu.Lock()
	subs := append([]backend.CameraEvents{}, c.subs...)
	c.mu.Unlock()
	for _, s := range subs {
		if s.Log != nil {
			for _, line := range lines {
				s.Log(line)
			}
		}
	}
}

// condense shortens device text for the log: a run of lines of the same
// kind, as the one a camera writes per unit of flash, becomes its first
// line and a count of the rest.
func condense(lines []string) []string {
	kind := func(line string) string {
		words := strings.Fields(line)
		if len(words) < 2 || !strings.Contains(line, "=") {
			return ""
		}
		// A row's kind is its words before the first key=value pair.
		var head []string
		for _, w := range words {
			if strings.Contains(w, "=") {
				break
			}
			head = append(head, w)
		}
		if len(head) == 1 {
			// "PLUGIN unit=…" and "PLUGIN plan=…" are told apart by their
			// first key.
			key, _, _ := strings.Cut(words[1], "=")
			head = append(head, key+"=")
		}
		return strings.Join(head, " ")
	}
	var out []string
	for i := 0; i < len(lines); {
		k := kind(lines[i])
		j := i + 1
		for k != "" && j < len(lines) && kind(lines[j]) == k {
			j++
		}
		out = append(out, lines[i])
		if more := j - i - 1; more > 2 {
			out = append(out, fmt.Sprintf("… and %d more lines like it", more))
		} else {
			out = append(out, lines[i+1:j]...)
		}
		i = j
	}
	return out
}

func (c *Camera) Subscribe(events backend.CameraEvents) {
	c.mu.Lock()
	c.subs = append(c.subs, events)
	info := c.info
	c.mu.Unlock()
	if events.Changed != nil {
		events.Changed(info)
	}
}

func (c *Camera) Info() backend.CameraInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info
}

// portChanged hears the camera's port come and go.
func (c *Camera) portChanged(ctx context.Context, port string) {
	c.mu.Lock()
	if ctx.Err() != nil || port == c.port {
		c.mu.Unlock()
		return
	}
	c.port = port
	c.connecting++
	attempt := c.connecting
	c.wake()
	if port == "" {
		c.info.Link, c.info.Trouble, c.info.Busy = backend.LinkDisconnected, backend.TroubleNone, nil
		after := c.changed()
		c.mu.Unlock()
		after()
		return
	}
	c.info.Link, c.info.Trouble = backend.LinkFound, backend.TroubleNone
	if c.unusable != nil {
		c.info.Trouble = backend.TroubleHelper
	}
	// A job that lost the camera reads it itself when it is back.
	own := c.job != nil
	after := c.changed()
	c.mu.Unlock()
	after()
	if c.unusable != nil {
		c.note("a camera is on USB, but the app cannot talk to it: "+c.unusable.Error(), true)
		return
	}
	if !own {
		go c.connect(ctx, attempt)
	}
}

// connect reads a camera that arrived, again and again while it is there
// and does not answer.
func (c *Camera) connect(ctx context.Context, attempt int) {
	wait := retryFirst
	for {
		c.mu.Lock()
		stale := c.connecting != attempt || c.job != nil
		c.mu.Unlock()
		if stale || ctx.Err() != nil {
			return
		}
		err := c.refresh(ctx)
		if err == nil {
			return
		}
		var f *backend.Failure
		trouble := backend.TroubleSilent
		if errors.As(err, &f) {
			switch f.Reason {
			case backend.ReasonBusy:
				trouble = backend.TroubleBusy
			case backend.ReasonNoCamera:
				// The port went as it was asked: the watch says so.
				trouble = backend.TroubleNone
			case backend.ReasonHelper:
				trouble = backend.TroubleHelper
			}
		}
		c.mu.Lock()
		if c.connecting != attempt {
			c.mu.Unlock()
			return
		}
		first := c.info.Trouble != trouble
		c.info.Trouble = trouble
		after := c.changed()
		c.mu.Unlock()
		after()
		if first && trouble != backend.TroubleNone {
			c.note("the camera on USB did not answer: "+err.Error(), true)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = retryLater
	}
}

// waitPort waits until the camera is on the cable, and returns its port.
func (c *Camera) waitPort(ctx context.Context) (string, error) {
	for {
		c.mu.Lock()
		port, arrived := c.port, c.arrived
		c.mu.Unlock()
		if port != "" {
			return port, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-arrived:
		}
	}
}

// exec runs zfc once the zfc before it has ended, and ends it when the
// time is up. progress and event may be nil.
func (c *Camera) exec(ctx context.Context, limit time.Duration, opt zfcli.Options, command []string) (*zfcli.Run, error) {
	if c.unusable != nil {
		return nil, c.unusable
	}
	c.run.Lock()
	defer c.run.Unlock()
	c.mu.Lock()
	port := c.port
	c.mu.Unlock()
	if port == "" {
		return nil, backend.ErrNoCamera
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	c.mu.Lock()
	c.ending = cancel
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.ending = nil
		c.mu.Unlock()
	}()
	opt.Port = port
	// The serial port alone is used, on every system: zfc's other way to
	// read the camera's status is not on all of them.
	opt.Flags = append([]string{"--no-ep0"}, opt.Flags...)
	return c.client.Run(ctx, opt, command)
}

// Abandon ends the zfc that runs, without a word to the camera: a job the
// camera has committed to goes on there. It is for an app that quits.
func (c *Camera) Abandon() {
	c.mu.Lock()
	end := c.ending
	c.mu.Unlock()
	if end != nil {
		end()
	}
}

// The commands of the refresh. The list of the card's files is not among
// them: it takes seconds on a card with many files, and is asked for when
// it is wanted (Files).
var refreshCommands = [][]string{
	{"hello"}, {"ver"}, {"status", "0"}, {"status", "1"}, {"status", "2"}, {"info"}, {"history"},
}

func (c *Camera) Refresh(ctx context.Context) error {
	c.mu.Lock()
	busy := c.job != nil
	c.mu.Unlock()
	if busy {
		return backend.ErrBusy
	}
	return c.refresh(ctx)
}

// refresh asks the camera everything the app shows of it, in one run.
func (c *Camera) refresh(ctx context.Context) error {
	run, err := c.exec(ctx, readTimeout, zfcli.Options{Flags: []string{"--keep-going"}}, zfcli.Batch(refreshCommands...))
	if f := unanswered(run, err); f != nil {
		return f
	}
	info, problem := read(run)
	if problem != "" {
		return &backend.Failure{Class: backend.FailInternal, Text: problem}
	}
	info.Core.Fit, info.Core.Wants = backend.FitOf(info.Core.Version, c.version), backend.Line(c.version)
	c.mu.Lock()
	if c.port == "" {
		// The camera left while it was read.
		c.mu.Unlock()
		return &backend.Failure{Class: backend.FailNotStarted, Reason: backend.ReasonNoCamera}
	}
	info.Link = backend.LinkConnected
	follow := info.Busy != nil && c.job == nil && !c.following
	if follow {
		c.following = true
	}
	// A ZFlashCore that does not fit is said once, when it is found.
	unfit := info.Core.Fit != c.info.Core.Fit || info.Core.Version != c.info.Core.Version
	c.info = info
	after := c.changed()
	c.mu.Unlock()
	after()
	if unfit && (info.Core.Fit == backend.FitOld || info.Core.Fit == backend.FitNew) {
		c.note(fmt.Sprintf("the camera runs ZFlashCore %s and the app works with ZFlashCore %s: no job is started on it", info.Core.Version, info.Core.Wants), true)
	}
	if follow {
		c.note("the camera is running a job this app did not start: following it", false)
		go c.followFound()
	}
	return nil
}

// followFound follows a job that was found running on the camera until it
// ends, then reads the camera again.
func (c *Camera) followFound() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer func() {
		c.mu.Lock()
		c.following = false
		c.mu.Unlock()
	}()
	for {
		select {
		case <-time.After(followEvery):
		}
		c.mu.Lock()
		gone := c.port == "" || c.watching == nil || c.job != nil
		c.mu.Unlock()
		if gone {
			return
		}
		status, _, ok := c.status(ctx)
		if !ok {
			continue
		}
		if !status.Busy() {
			c.refresh(ctx)
			return
		}
		c.mu.Lock()
		c.info.Busy = busyJob(status)
		after := c.changed()
		c.mu.Unlock()
		after()
	}
}

// status asks the camera what it does now. It reports false for a camera
// that did not answer.
func (c *Camera) status(ctx context.Context) (zfcli.Status, zfcli.Legs, bool) {
	run, err := c.exec(ctx, readTimeout, zfcli.Options{Flags: []string{"--keep-going"}}, zfcli.Batch([]string{"status", "0"}, []string{"status", "3"}))
	if err != nil || run == nil {
		return zfcli.Status{}, zfcli.Legs{}, false
	}
	var status zfcli.Status
	var legs zfcli.Legs
	found := false
	for i := range run.Results {
		if s, ok := run.Results[i].Status(); ok {
			status, found = s, true
		}
		if l, ok := run.Results[i].Legs(); ok {
			legs = l
		}
	}
	return status, legs, found
}

func (c *Camera) Files(ctx context.Context) ([]backend.CardFile, error) {
	c.mu.Lock()
	busy, connected := c.job != nil, c.info.Link == backend.LinkConnected
	c.mu.Unlock()
	switch {
	case busy:
		return nil, backend.ErrBusy
	case !connected:
		return nil, backend.ErrNoCamera
	}
	run, err := c.exec(ctx, listTimeout, zfcli.Options{}, []string{"list"})
	if f := unanswered(run, err); f != nil {
		return nil, f
	}
	result := run.Result("list")
	if f := refusal(result, "list"); f != nil {
		return nil, f
	}
	var files []backend.CardFile
	for _, f := range zfcli.ParseList(result.Text) {
		if f.IsPatch() {
			files = append(files, backend.CardFile{Name: f.Name, Size: f.Bytes})
		}
	}
	return files, nil
}

var _ backend.Camera = (*Camera)(nil)

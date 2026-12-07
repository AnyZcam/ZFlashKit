package zfcli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Client runs zfc.
type Client struct {
	// Path is the zfc program.
	Path string
	// Env is added to the environment of each run.
	Env []string
	// Trace, when it is set, is told of each run once it has ended.
	Trace func(*Run)
}

// Options are how a run of zfc is started and followed.
type Options struct {
	// Port is the camera's serial port, which zfc gets as --tty.
	Port string
	// Flags are zfc's own flags, the ones that go before a command, as
	// "--keep-going".
	Flags []string
	// Progress is called with each progress record, and Event with each
	// other record of standard error. They are called from the goroutine
	// that reads standard error, one record at a time.
	Progress func(Progress)
	Event    func(Event)
	// Result is called with each result as zfc prints it, from the
	// goroutine that reads standard output: a batch tells that way which
	// of its commands it has done.
	Result func(Result)
	// Interrupt asks zfc, when it is closed, to stop its job cleanly:
	// zfc then cancels the job at the next point the protocol allows and
	// prints its result. On Windows, which has no signal for this, zfc is
	// ended instead, and the run reports Killed.
	Interrupt <-chan struct{}
}

// Line is a line zfc printed.
type Line struct {
	// Err is whether it was on standard error.
	Err bool
	// At is when it came, from the start of the run.
	At   time.Duration
	Text string
}

// Run is one run of zfc: what it was asked, and what it printed.
type Run struct {
	// Args are the arguments zfc was started with.
	Args []string
	// Results are the records of standard output, one per command that
	// ran.
	Results []Result
	// Hello is the handshake, or nil when the camera never answered.
	Hello *Event
	// Failure is why zfc could not start its first command, or nil. No
	// result is printed for the commands then.
	Failure *Event
	// NotSent are the commands zfc did not run.
	NotSent []string
	// Exit is zfc's exit code, or -1 for a zfc that was ended.
	Exit int
	// Killed is whether the app ended zfc: the context was done, or it
	// was interrupted on a system that cannot ask it to stop.
	Killed bool
	// Interrupted is whether zfc was asked to stop.
	Interrupted bool
	// Stray are the lines that were not the JSON zfc prints.
	Stray []string
	// Took is how long zfc ran.
	Took time.Duration
	// Lines are the lines it printed, in the order they were read, for a
	// bug report. A long line is cut, and a long run keeps its first and
	// last lines.
	Lines []Line
}

// Result returns the result of the command named op, the last one when it
// ran more than once, or nil.
func (r *Run) Result(op string) *Result {
	for i := len(r.Results) - 1; i >= 0; i-- {
		if r.Results[i].Op == op {
			return &r.Results[i]
		}
	}
	return nil
}

// Last returns the last result zfc printed, or nil.
func (r *Run) Last() *Result {
	if len(r.Results) == 0 {
		return nil
	}
	return &r.Results[len(r.Results)-1]
}

// Batch joins commands for one run of zfc: one handshake for all of them.
// Each command is its words, as {"status", "0"}.
func Batch(commands ...[]string) []string {
	if len(commands) == 1 {
		return commands[0]
	}
	args := []string{"batch"}
	for i, c := range commands {
		if i > 0 {
			// The separator goes right after a command's operands: without
			// it a command with an optional operand would take the next
			// command's name for it.
			args = append(args, "--next")
		}
		args = append(args, c...)
	}
	return args
}

// The limits of what a run keeps of zfc's output.
const (
	maxLineBytes  = 16 << 20 // a result can carry a megabyte of device text
	keptLineBytes = 16 << 10
	keptLines     = 400
)

// Run starts zfc with a command, or with several joined by Batch, and
// waits for it to end. It returns an error when zfc could not be started;
// everything else, a camera that is not there included, is in the Run.
//
// When ctx is done zfc is ended at once, without a word to the camera: a
// job the camera has committed to goes on there.
func (c *Client) Run(ctx context.Context, opt Options, command []string) (*Run, error) {
	if c.Path == "" {
		return nil, ErrMissing
	}
	var args []string
	if opt.Port != "" {
		args = append(args, "--tty", opt.Port)
	}
	args = append(args, opt.Flags...)
	args = append(args, command...)

	run := &Run{Args: args, Exit: -1}
	cmd := exec.Command(c.Path, args...)
	hide(cmd)
	cmd.Env = append(os.Environ(), c.Env...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start zfc: %w", err)
	}

	var mu sync.Mutex // guards run while the two readers fill it
	keep := func(errStream bool, text string) {
		if len(text) > keptLineBytes {
			text = text[:keptLineBytes] + "…"
		}
		line := Line{Err: errStream, At: time.Since(start), Text: text}
		if len(run.Lines) >= keptLines {
			// The middle of a long run is its progress: the start and the
			// end say what happened.
			copy(run.Lines[keptLines/2:], run.Lines[keptLines/2+1:])
			run.Lines[len(run.Lines)-1] = line
			return
		}
		run.Lines = append(run.Lines, line)
	}

	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		scan(stdout, func(text string) {
			var result Result
			ok := json.Unmarshal([]byte(text), &result) == nil && result.Op != ""
			mu.Lock()
			keep(false, text)
			if ok {
				run.Results = append(run.Results, result)
			} else {
				run.Stray = append(run.Stray, text)
			}
			mu.Unlock()
			if ok && opt.Result != nil {
				opt.Result(result)
			}
		})
	}()
	go func() {
		defer readers.Done()
		scan(stderr, func(text string) {
			var kind struct {
				T string `json:"t"`
			}
			if json.Unmarshal([]byte(text), &kind) != nil || kind.T == "" {
				mu.Lock()
				keep(true, text)
				run.Stray = append(run.Stray, text)
				mu.Unlock()
				return
			}
			if kind.T == "progress" {
				var p Progress
				if json.Unmarshal([]byte(text), &p) == nil {
					mu.Lock()
					keep(true, text)
					mu.Unlock()
					if opt.Progress != nil {
						opt.Progress(p)
					}
				}
				return
			}
			var event Event
			if json.Unmarshal([]byte(text), &event) != nil {
				// A record whose fields are not what this package expects is
				// kept by its kind alone.
				event = Event{T: kind.T}
			}
			mu.Lock()
			keep(true, text)
			switch event.T {
			case "hello":
				e := event
				run.Hello = &e
			case "error":
				e := event
				run.Failure = &e
				run.NotSent = event.NotSent
			case "exit":
				run.NotSent = event.NotSent
			}
			mu.Unlock()
			if opt.Event != nil {
				opt.Event(event)
			}
		})
	}()

	// zfc is ended when ctx is done, and asked to stop when Interrupt is
	// closed; watch ends with the run.
	done := make(chan struct{})
	var watch sync.WaitGroup
	watch.Add(1)
	go func() {
		defer watch.Done()
		ask := opt.Interrupt
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				mu.Lock()
				run.Killed = true
				mu.Unlock()
				cmd.Process.Kill()
				return
			case <-ask:
				ask = nil // once
				mu.Lock()
				run.Interrupted = true
				mu.Unlock()
				if interrupt(cmd.Process) != nil {
					mu.Lock()
					run.Killed = true
					mu.Unlock()
					cmd.Process.Kill()
					return
				}
			}
		}
	}()

	readers.Wait()
	err = cmd.Wait()
	close(done)
	watch.Wait()
	run.Took = time.Since(start)

	var exit *exec.ExitError
	switch {
	case err == nil:
		run.Exit = 0
	case errors.As(err, &exit):
		run.Exit = exit.ExitCode() // -1 for a zfc ended by a signal
		if run.Killed {
			// Windows has no signals: a zfc that was ended there has the
			// code the ending gave it, 1, which zfc itself gives for a
			// camera that refused.
			run.Exit = -1
		}
	default:
		run.Exit = -1
	}
	if c.Trace != nil {
		c.Trace(run)
	}
	return run, nil
}

// scan calls fn with each line r gives, however long.
func scan(r io.Reader, fn func(line string)) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64<<10), maxLineBytes)
	for s.Scan() {
		if line := strings.TrimRight(s.Text(), "\r"); line != "" {
			fn(line)
		}
	}
	// A line beyond the limit ends the scan: the rest is read and dropped,
	// so that zfc does not block on a pipe nobody reads.
	io.Copy(io.Discard, r)
}

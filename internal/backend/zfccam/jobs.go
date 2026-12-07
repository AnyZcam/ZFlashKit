package zfccam

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"zflashkit/internal/backend"
	"zflashkit/internal/zfcli"
)

// job is the firmware job that runs.
type job struct {
	op backend.Op
	// stop is closed when the user stops the job.
	stop chan struct{}
	once sync.Once

	mu sync.Mutex
	// committed is whether the camera goes on with the job whatever
	// happens to the connection.
	committed bool
	// last is the progress told last.
	last backend.Progress
}

// begin starts a job, or says why it cannot start.
func (c *Camera) begin(op backend.Op) (*job, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.unusable != nil:
		return nil, &backend.Failure{Class: backend.FailInternal, Reason: backend.ReasonHelper, Text: c.unusable.Error()}
	case c.job != nil:
		return nil, backend.ErrBusy
	case c.port == "" || c.info.Link != backend.LinkConnected:
		return nil, &backend.Failure{Class: backend.FailNotStarted, Reason: backend.ReasonNoCamera}
	}
	j := &job{op: op, stop: make(chan struct{})}
	c.job = j
	return j, nil
}

func (c *Camera) end(j *job) {
	c.mu.Lock()
	if c.job == j {
		c.job = nil
	}
	c.mu.Unlock()
}

func (c *Camera) Stop() error {
	c.mu.Lock()
	j := c.job
	c.mu.Unlock()
	if j == nil {
		return errors.New("no job is running")
	}
	j.mu.Lock()
	late := j.committed
	j.mu.Unlock()
	if late {
		return backend.ErrTooLate
	}
	j.once.Do(func() { close(j.stop) })
	return nil
}

// stopped reports whether the user asked for the job to stop.
func (j *job) stopped() bool {
	select {
	case <-j.stop:
		return true
	default:
		return false
	}
}

// translate puts a progress record of zfc into the app's words. It reports
// false for a record that says nothing the app shows.
func (j *job) translate(p zfcli.Progress) (backend.Progress, bool) {
	out := backend.Progress{}
	switch {
	case p.Activity == "" || p.Activity == zfcli.ActivityTransfer:
		// A file on its way to the card: zfc counts its bytes itself.
		if p.Announced == nil || *p.Announced == 0 {
			if p.Activity == "" {
				return out, false
			}
			out.Stage = backend.StageUpload
			break
		}
		out.Stage, out.Bytes = backend.StageUpload, true
		out.Total = int64(*p.Announced)
		out.Done = min(p.HostBytes, out.Total)
	case p.Activity == zfcli.ActivityIdle || p.Activity == zfcli.ActivityStopping:
		return out, false
	default:
		out.Stage = stageOf(j.op, p.Activity)
		if p.Total != nil && p.Done != nil && *p.Total != zfcli.Unknown && *p.Total > 0 {
			out.Done, out.Total = int64(*p.Done), int64(*p.Total)
		}
		out.Committed = committed(p.Activity)
		if j.op == backend.OpFlash {
			// A flash is the camera's once it writes; what goes before
			// is reading the files.
			out.Committed = p.Activity == zfcli.ActivityTarget || p.Activity == zfcli.ActivityVerify || p.Activity == zfcli.ActivityCleanup
			if out.Stage != backend.StageCleanup {
				out.Legs = legsOf(p.EG, p.LI)
			}
		}
	}
	j.mu.Lock()
	if out.Committed {
		j.committed = true
	}
	out.Committed = j.committed
	j.last = out
	j.mu.Unlock()
	return out, true
}

// legsOf is the two regions of a flash, where the camera reports them.
func legsOf(eg, li *zfcli.Leg) []backend.Leg {
	var legs []backend.Leg
	add := func(region backend.Region, l *zfcli.Leg) {
		if l == nil || l.State == "idle" && l.UnitsTotal == 0 {
			return
		}
		leg := backend.Leg{Region: region, Done: int64(l.UnitsDone), Active: l.State == "running"}
		if l.UnitsTotal != zfcli.Unknown {
			leg.Total = int64(l.UnitsTotal)
		}
		legs = append(legs, leg)
	}
	add(backend.RegionMain, eg)
	add(backend.RegionNAND, li)
	return legs
}

// command runs one command of a job, tells its progress, and passes on
// what the camera wrote.
func (c *Camera) command(ctx context.Context, j *job, limit time.Duration, command []string, progress func(backend.Progress)) (*zfcli.Run, error) {
	return c.commands(ctx, j, limit, command, progress, nil)
}

// commands is command for a batch: done, which may be nil, is told each of
// its commands as it ends.
func (c *Camera) commands(ctx context.Context, j *job, limit time.Duration, command []string, progress func(backend.Progress), done func(zfcli.Result)) (*zfcli.Run, error) {
	c.note("zfc "+describe(command), false)
	opt := zfcli.Options{
		Flags:     []string{"--progress-interval", "500ms"},
		Interrupt: j.stop,
		Result:    done,
		Progress: func(p zfcli.Progress) {
			if out, ok := j.translate(p); ok && progress != nil {
				progress(out)
			}
		},
		Event: func(e zfcli.Event) {
			if e.T == "note" && e.Msg != "" {
				c.note("zfc: "+e.Msg, false)
			}
		},
	}
	run, err := c.exec(ctx, limit, opt, command)
	if run == nil {
		return run, err
	}
	for i := range run.Results {
		r := &run.Results[i]
		if r.Staging != nil {
			c.said(r.Staging.Text)
		}
		c.said(r.Text)
		line := fmt.Sprintf("zfc %s: %s", r.Op, r.Result)
		if i == len(run.Results)-1 {
			// How long the run took, which may be several commands.
			line += fmt.Sprintf(" in %.1f s", run.Took.Seconds())
		}
		if !r.OK() {
			line += " (" + said(r) + ")"
		}
		c.note(line, !r.OK())
	}
	if run.Failure != nil && len(run.Results) == 0 {
		c.note("zfc: "+run.Failure.Error+": "+run.Failure.Msg, true)
	}
	return run, err
}

// describe is a command for the log: its words, a file by its name alone.
func describe(command []string) string {
	words := append([]string{}, command...)
	for i := 1; i < len(words); i++ {
		if words[i-1] == "--in" {
			words[i] = filepath.Base(words[i])
		}
	}
	return strings.Join(words, " ")
}

// last is the result of a run of one command, or nil.
func last(run *zfcli.Run) *zfcli.Result {
	if run == nil {
		return nil
	}
	return run.Last()
}

// harmless returns the failure of a command that does not change the
// camera's firmware (a check, a file to the card), or nil when it was done:
// whatever went wrong, the firmware is as it was.
func (c *Camera) harmless(ctx context.Context, run *zfcli.Run, err error) *backend.Failure {
	if f := unanswered(run, err); f != nil {
		if run != nil && run.Interrupted {
			f = &backend.Failure{Class: backend.FailStopped}
		}
		return f
	}
	r := last(run)
	if run.Interrupted {
		// Where zfc could not be asked to stop, it was ended, and what it
		// had the camera do is stopped by its number.
		if run.Killed {
			c.cancelLeft(ctx)
		}
		return &backend.Failure{Class: backend.FailStopped, Text: said(r)}
	}
	if lost(r) {
		return &backend.Failure{Class: backend.FailRefused, Reason: backend.ReasonLost, Text: said(r)}
	}
	// In a batch the last result is that of the command that failed: the
	// ones after it were not run.
	return refusal(r, r.Op)
}

// cancelLeft stops a job zfc left running on the camera, and waits for the
// camera to be idle.
func (c *Camera) cancelLeft(ctx context.Context) {
	status, _, ok := c.status(ctx)
	if !ok || !status.Busy() || status.JobSerial == 0 {
		return
	}
	c.note("stopping the job the camera still runs", false)
	c.exec(ctx, readTimeout, zfcli.Options{}, []string{"cancel", strconv.FormatUint(uint64(status.JobSerial), 10)})
	for i := 0; i < 40; i++ {
		if status, _, ok := c.status(ctx); ok && !status.Busy() {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// follow follows a job whose connection was lost until the camera is idle:
// it waits for the camera to be on the cable, and asks it how far it is.
func (c *Camera) follow(ctx context.Context, j *job, progress func(backend.Progress)) error {
	for {
		if _, err := c.waitPort(ctx); err != nil {
			return err
		}
		if status, legs, ok := c.status(ctx); ok {
			if !status.Busy() {
				return nil
			}
			p := backend.Progress{Stage: stageOf(j.op, status.Activity), Done: int64(status.Done), Committed: true, Lost: true}
			if status.Total != zfcli.Unknown {
				p.Total = int64(status.Total)
			}
			if j.op == backend.OpFlash && legs.Active {
				p.Legs = legsOf(legs.EG.Leg(), legs.LI.Leg())
			}
			if progress != nil {
				progress(p)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(followEvery):
		}
	}
}

// reread reads the camera again after a job, trying a few times: a camera
// that just came back may not answer at once.
func (c *Camera) reread(ctx context.Context) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryFirst):
			}
		}
		if err = c.refresh(ctx); err == nil {
			return nil
		}
	}
	return err
}

// settle ends a command that changes the camera's plugin (install, revert):
// it returns nil when the plugin is as the command leaves it, and else the
// failure, of the class the camera's state says.
//
// The rule is that the error explains and the camera's state decides. A
// command that got no answer is not run again: the camera is followed until
// it is idle, and asked where it stands.
func (c *Camera) settle(ctx context.Context, j *job, run *zfcli.Run, err error, op string, progress func(backend.Progress)) error {
	want := backend.PluginInstalled
	if op == "revert" {
		want = backend.PluginNone
	}
	failure, uncertain, sent := outcome(run, err, op)
	if !sent {
		return failure
	}
	if failure == nil {
		c.reread(ctx)
		return nil
	}
	stopped := failure.Class == backend.FailStopped
	if stopped && run != nil && run.Killed {
		c.cancelLeft(ctx)
	}
	if uncertain {
		c.note("the connection was lost during the job: following the camera", true)
		j.mu.Lock()
		p := j.last
		j.committed = true
		j.mu.Unlock()
		p.Lost, p.Committed = true, true
		if progress != nil {
			progress(p)
		}
		if err := c.follow(ctx, j, progress); err != nil {
			return failure
		}
	}
	if err := c.reread(ctx); err != nil {
		return failure
	}
	state := c.Info().Plugin.State
	switch {
	case state == backend.PluginInterrupted:
		// The write did not complete, whatever stopped it.
		if !stopped {
			failure.Class = backend.FailInterrupted
		}
	case uncertain && state == want:
		c.note("the camera completed the job on its own", false)
		return nil
	case uncertain:
		// The camera never began: the link went before it committed.
		failure.Class, failure.Reason = backend.FailRefused, backend.ReasonLost
	case failure.Class == backend.FailInterrupted && state != backend.PluginUnavailable:
		// It failed after it had begun, and left its transaction whole.
		failure.Class = backend.FailRefused
	}
	return failure
}

// outcome reads how a command that changes the camera ended: its failure
// (nil when it was done), whether the end is not known (it went out and no
// answer came), and whether anything was sent at all.
func outcome(run *zfcli.Run, err error, op string) (failure *backend.Failure, uncertain, sent bool) {
	r := last(run)
	switch {
	case r != nil && lost(r):
		return &backend.Failure{Class: backend.FailUnknown, Reason: backend.ReasonLost, Text: said(r)}, true, true
	case r != nil:
		return refusal(r, op), false, true
	case run != nil && run.Hello != nil:
		// zfc reached the camera, and ended before it printed how the
		// command went.
		return &backend.Failure{Class: backend.FailUnknown, Reason: backend.ReasonLost, Text: "zfc ended without a result"}, true, true
	}
	return unanswered(run, err), false, false
}

func (c *Camera) Install(ctx context.Context, plugin backend.PluginSource, progress func(backend.Progress)) error {
	j, err := c.begin(backend.OpInstall)
	if err != nil {
		return err
	}
	defer c.end(j)

	name := plugin.CardName
	check := []string{"check", name}
	if plugin.Path != "" {
		// The file goes to the card first, in the same run: the camera
		// then checks the copy it has.
		name = CardName(plugin.Path)
		check = zfcli.Batch([]string{"upload", name, "--in", plugin.Path}, []string{"check", name})
	}
	if name == "" {
		return &backend.Failure{Class: backend.FailNotStarted, Reason: backend.ReasonFile, Text: "no plugin file"}
	}

	// The camera checks the file against its firmware, without writing.
	// Only a file that passes is installed. The check itself reports no
	// progress: it is begun when the upload has ended.
	run, err := c.commands(ctx, j, checkTimeout, check, progress, func(r zfcli.Result) {
		if r.Op == "upload" && r.OK() && progress != nil {
			progress(backend.Progress{Stage: backend.StageCheck})
		}
	})
	if f := c.harmless(ctx, run, err); f != nil {
		return f
	}
	if upload, ok := run.Result("upload").Upload(); ok {
		// The name the file has on the card is the one the camera gave.
		name = upload.Name
	}
	result := run.Result("check")
	if result == nil || !strings.Contains(result.Text, "DONE PLUGIN CHECK") {
		return &backend.Failure{Class: backend.FailRefused, Text: "the camera did not say the plugin checked: " + said(last(run))}
	}

	if j.stopped() {
		// The user stopped the job while the camera checked: the install
		// is not begun.
		return &backend.Failure{Class: backend.FailStopped}
	}
	run, err = c.command(ctx, j, writeTimeout, []string{"install", name}, progress)
	return c.settle(ctx, j, run, err, "install", progress)
}

func (c *Camera) Revert(ctx context.Context, progress func(backend.Progress)) error {
	j, err := c.begin(backend.OpRevert)
	if err != nil {
		return err
	}
	defer c.end(j)
	run, err := c.command(ctx, j, writeTimeout, []string{"revert"}, progress)
	return c.settle(ctx, j, run, err, "revert", progress)
}

// The names the firmware images of a flash have on the card.
const (
	cardMain = "EGFLASH.BIN"
	cardNAND = "LIFLASH.BIN"
)

func (c *Camera) Flash(ctx context.Context, images backend.FlashImages, progress func(backend.Progress)) error {
	j, err := c.begin(backend.OpFlash)
	if err != nil {
		return err
	}
	defer c.end(j)

	type image struct {
		path, card string
		size       int64
		crc        string
	}
	var list []image
	var total int64
	for _, im := range []image{{path: images.Main, card: cardMain}, {path: images.NAND, card: cardNAND}} {
		if im.path == "" {
			continue
		}
		size, crc, err := checksum(im.path)
		if err != nil {
			return &backend.Failure{Class: backend.FailNotStarted, Reason: backend.ReasonFile, Text: err.Error()}
		}
		im.size, im.crc = size, crc
		total += size
		list = append(list, im)
	}
	if len(list) == 0 {
		return &backend.Failure{Class: backend.FailNotStarted, Reason: backend.ReasonFile, Text: "no firmware image"}
	}
	mode, names := "both", []string{cardMain, cardNAND}
	if len(list) == 1 {
		mode, names = "eg", []string{list[0].card}
		if list[0].card == cardNAND {
			mode = "li"
		}
	}

	// The images go to the card, unless the card has them already: the
	// camera says what it has, by its size and checksum.
	var sent int64
	upload := func(done int64) {
		if progress != nil {
			progress(backend.Progress{Stage: backend.StageUpload, Done: sent + done, Total: total, Bytes: true})
		}
	}
	upload(0)
	for _, im := range list {
		run, err := c.command(ctx, j, readTimeout, []string{"card-hash", im.card}, nil)
		if f := unanswered(run, err); f != nil {
			return f
		}
		have := false
		if r := last(run); r.OK() {
			if hash, ok := r.CardHash(); ok {
				have = int64(hash.ByteCount) == im.size && strings.EqualFold(hash.CRC32, im.crc)
			}
		}
		if !have {
			run, err = c.command(ctx, j, pushTimeout, []string{"push", im.card, "--in", im.path}, func(p backend.Progress) {
				if p.Bytes {
					upload(p.Done)
				}
			})
			if f := c.harmless(ctx, run, err); f != nil {
				return f
			}
		}
		sent += im.size
		upload(0)
	}

	// The camera checks the images, without writing. The flash checks them
	// again as it begins; asked for on its own first, a file the camera
	// turns down is known for what it is before a job is begun.
	if progress != nil {
		progress(backend.Progress{Stage: backend.StageCheck})
	}
	run, err := c.command(ctx, j, checkTimeout, append([]string{"flash", "--check", mode}, names...), nil)
	if f := c.harmless(ctx, run, err); f != nil {
		if f.Class == backend.FailRefused && f.Reason != backend.ReasonLost && f.Reason != backend.ReasonCard {
			f.Reason = backend.ReasonImage
		}
		return f
	}

	if j.stopped() {
		return &backend.Failure{Class: backend.FailStopped}
	}
	// The flash itself: the camera checks the images, writes them, reads
	// them back, and then discards its record of a plugin, which is about
	// the firmware that was there before.
	run, err = c.command(ctx, j, flashTimeout, append([]string{"flash", mode}, names...), progress)
	failure, uncertain, sentAny := outcome(run, err, "flash")
	if !sentAny {
		return failure
	}
	if failure == nil {
		c.reread(ctx)
		return nil
	}
	if uncertain {
		c.note("the connection was lost during the flash: following the camera", true)
		j.mu.Lock()
		p := j.last
		j.committed = true
		j.mu.Unlock()
		p.Lost, p.Committed = true, true
		if progress != nil {
			progress(p)
		}
		if err := c.follow(ctx, j, progress); err != nil {
			return failure
		}
		// The camera says how its last job ended.
		status, _, ok := c.status(ctx)
		c.reread(ctx)
		switch {
		case !ok || status.Operation != "0x17":
		case status.JobResult == "success":
			c.note("the camera completed the flash on its own", false)
			return nil
		case status.JobResult == "failed" || status.JobResult == "cancelled" || status.JobResult == "recovery_required":
			failure.Class = backend.FailInterrupted
		}
		return failure
	}
	c.reread(ctx)
	if r := last(run); r != nil && failure.Class == backend.FailRefused && flashWrote(r) {
		failure.Class = backend.FailInterrupted
	}
	return failure
}

// flashWrote reports whether a flash that failed may have written: it then
// leaves a firmware that is neither the old nor the new one. The camera
// says so itself; where it does not, the activity it failed in tells.
func flashWrote(r *zfcli.Result) bool {
	switch {
	case strings.Contains(r.Text, "changed_possible=1"):
		return true
	case strings.Contains(r.Text, "changed_possible=0"):
		return false
	}
	phase := r.PhaseNumber()
	return phase == zfcli.PhaseTarget || phase == zfcli.PhaseVerify || phase == zfcli.PhaseCleanup
}

// checksum returns the size of a file and its CRC-32, as the camera gives
// that of a file on its card.
func checksum(path string) (int64, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := crc32.NewIEEE()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, fmt.Sprintf("%08x", h.Sum32()), nil
}

// CardName is the name a plugin file gets on the camera's card. A plain
// name is kept, since the camera records it and shows it as the plugin's
// name; any other is replaced by one made from it.
func CardName(path string) string {
	base := filepath.Base(path)
	plain := len(base) > 0 && len(base) <= 60 && base[0] != ' ' && base[0] != '.'
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_', r == ' ':
		default:
			plain = false
		}
	}
	if plain && !strings.HasSuffix(base, " ") && !strings.HasSuffix(base, ".") {
		return base
	}
	ext := strings.ToLower(filepath.Ext(base))
	if ext != ".spt" {
		ext = ".zplugin"
	}
	h := fnv.New32a()
	h.Write([]byte(base))
	return fmt.Sprintf("plugin-%08x%s", h.Sum32(), ext)
}

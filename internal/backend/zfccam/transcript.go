package zfccam

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"zflashkit/internal/zfcli"
)

// transcript keeps the last runs of zfc, for a bug report.
type transcript struct {
	mu   sync.Mutex
	runs []traced
}

type traced struct {
	at  time.Time
	run *zfcli.Run
}

// How much a bug report carries.
const (
	keptRuns     = 30
	reportedHead = 12
	reportedTail = 30
)

func (t *transcript) add(run *zfcli.Run) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.runs = append(t.runs, traced{time.Now(), run})
	if len(t.runs) > keptRuns {
		t.runs = append(t.runs[:0], t.runs[len(t.runs)-keptRuns:]...)
	}
}

// EnvTrace names the environment variable that names a file to which every
// run of zfc is written as it ends, whole and as zfc printed it: for
// development, to see what a camera really says. It holds the camera's
// serial number, which a bug report leaves out.
const EnvTrace = "ZFLASHKIT_ZFC_TRACE"

// record writes a run to the file EnvTrace names, if it names one.
func record(run *zfcli.Run) {
	path := os.Getenv(EnvTrace)
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "# %s zfc %s (exit %d, killed %v, %.2f s)\n", time.Now().Format(time.RFC3339), strings.Join(run.Args, " "), run.Exit, run.Killed, run.Took.Seconds())
	for _, line := range run.Lines {
		stream := "out"
		if line.Err {
			stream = "err"
		}
		fmt.Fprintf(f, "%s %d %s\n", stream, line.At.Milliseconds(), line.Text)
	}
}

// What a report leaves out: the serial numbers of the camera and of its
// card, and the raw bytes of the status views, which hold them too.
var (
	serials  = regexp.MustCompile(`"((?:card_)?serial)":"[^"]*"`)
	rawViews = regexp.MustCompile(`,?"hex":"[0-9a-fA-F]*"`)
)

// Transcript is what zfc was asked and what it printed, in its last runs,
// as text for a bug report. File names stand for the paths of files on this
// computer, and the camera's serial numbers are left out.
func (c *Camera) Transcript() string {
	c.trace.mu.Lock()
	runs := append([]traced{}, c.trace.runs...)
	c.trace.mu.Unlock()
	var b strings.Builder
	for _, t := range runs {
		args := append([]string{}, t.run.Args...)
		for i := 1; i < len(args); i++ {
			if args[i-1] == "--in" || args[i-1] == "--out" {
				args[i] = filepath.Base(args[i])
			}
		}
		end := fmt.Sprintf("exit %d", t.run.Exit)
		if t.run.Killed {
			end = "ended by the app"
		}
		fmt.Fprintf(&b, "%s $ zfc %s  (%s, %.1f s)\n", t.at.Format("15:04:05"), strings.Join(args, " "), end, t.run.Took.Seconds())
		lines := t.run.Lines
		skipped := 0
		if len(lines) > reportedHead+reportedTail {
			skipped = len(lines) - reportedHead - reportedTail
		}
		for i, line := range lines {
			if skipped > 0 && i == reportedHead {
				fmt.Fprintf(&b, "    … %d lines …\n", skipped)
			}
			if skipped > 0 && i >= reportedHead && i < reportedHead+skipped {
				continue
			}
			stream := "out"
			if line.Err {
				stream = "err"
			}
			text := serials.ReplaceAllString(line.Text, `"$1":"-"`)
			text = rawViews.ReplaceAllString(text, "")
			fmt.Fprintf(&b, "    %s +%.2fs %s\n", stream, line.At.Seconds(), text)
		}
	}
	return b.String()
}

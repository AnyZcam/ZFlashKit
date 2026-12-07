package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Level is how a line of the log is drawn.
type Level string

// The levels of the log.
const (
	LevelDim  Level = "dim"
	LevelInfo Level = "info"
	LevelOK   Level = "ok"
	LevelWarn Level = "warn"
)

// Source is who wrote a line of the log.
type Source string

// The sources of the log: the app, and ZFlashCore on the camera.
const (
	SourceApp Source = "app"
	SourceOS  Source = "os"
)

// LogLine is a line of the session's log.
type LogLine struct {
	// Seq numbers the lines of the session, from 1.
	Seq int `json:"seq"`
	// Time is the time of day, as 15:04:05.
	Time    string `json:"time"`
	Message string `json:"message"`
	Level   Level  `json:"level"`
	Source  Source `json:"source"`
}

// LogAdded is sent with each new line of the log.
var LogAdded = mygo.NewEvent[LogLine]("log")

// issuesURL is where Report Bug sends the user. There is no public issue
// tracker yet: until there is, Report Bug copies the log and says so in it.
const issuesURL = ""

// maxLogLines is how many lines the session keeps.
const maxLogLines = 500

// Log is everything ZFlashKit and ZFlashCore did in this session.
type Log struct {
	mu    sync.Mutex
	seq   int
	lines []LogLine
	// report returns what a bug report carries beside the log: what the
	// program that talks to the camera was asked, and what it answered.
	report func() string
}

// say adds a line to the log and tells the pages.
func (l *Log) say(message string, level Level, source Source) {
	line := LogLine{Time: time.Now().Format("15:04:05"), Message: message, Level: level, Source: source}
	l.mu.Lock()
	l.seq++
	line.Seq = l.seq
	l.lines = append(l.lines, line)
	if len(l.lines) > maxLogLines {
		l.lines = append(l.lines[:0], l.lines[len(l.lines)-maxLogLines:]...)
	}
	l.mu.Unlock()
	// Also on standard error, which `mygo dev` and a terminal show.
	fmt.Fprintln(os.Stderr, line.Time, tag(source), message)
	LogAdded.Broadcast(line)
}

// tag is how the log names a source.
func tag(source Source) string {
	if source == SourceOS {
		return "[ZFlashCore]"
	}
	return "[ZFlashKit]"
}

// app, ok, warn and dim add a line of the app's.
func (l *Log) app(message string)  { l.say(message, LevelInfo, SourceApp) }
func (l *Log) ok(message string)   { l.say(message, LevelOK, SourceApp) }
func (l *Log) warn(message string) { l.say(message, LevelWarn, SourceApp) }
func (l *Log) dim(message string)  { l.say(message, LevelDim, SourceApp) }

// Lines returns the log, oldest line first.
func (l *Log) Lines() []LogLine {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LogLine{}, l.lines...)
}

// Add writes a line of the app's to the log: what the user did in the page.
func (l *Log) Add(message string, level Level) {
	switch level {
	case LevelDim, LevelOK, LevelWarn:
	default:
		level = LevelInfo
	}
	l.say(message, level, SourceApp)
}

// text is the log as plain text, a line per line.
func (l *Log) text() string {
	var b strings.Builder
	for _, line := range l.Lines() {
		b.WriteString(line.Time + " " + tag(line.Source) + " " + line.Message + "\n")
	}
	return b.String()
}

// Copy puts the log on the clipboard.
func (l *Log) Copy() {
	mygo.Clipboard.WriteText(strings.TrimRight(l.text(), "\n"))
}

// Report starts a bug report: the log goes to the clipboard, and the issue
// tracker opens in the browser.
func (l *Log) Report() {
	text := strings.TrimRight(l.text(), "\n")
	if l.report != nil {
		if more := strings.TrimRight(l.report(), "\n"); more != "" {
			text += "\n\n--- zfc ---\n" + more
		}
	}
	mygo.Clipboard.WriteText(text)
	if issuesURL == "" {
		l.app("bug report: log copied to the clipboard (no issue tracker to open yet)")
		return
	}
	l.app("bug report: open issue page, log copied to the clipboard")
	mygo.Shell.OpenExternal(issuesURL)
}

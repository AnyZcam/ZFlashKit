// Package zfcli runs ZFlashCli, the command-line client of ZFlashCore, and
// reads what it prints. The comments call it zfc, its short name.
//
// zfc is a program of its own (the ZFlashCli repository), which the app
// ships as a helper executable. No connection stays open: each Run starts
// zfc once, and zfc takes the camera's serial port, runs its commands and
// lets go of it. It prints one JSON result per command on standard output,
// and JSON lines for the handshake, the progress and its errors on standard
// error. That contract is ZFlashCli's docs/GUIDE-PRODUCTION.md and its own
// help.
//
// The package is called zfcli, and not zfc, because "zfc" is already the
// Nikon Z fc in package cameras.
package zfcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// EnvPath names the environment variable that says which zfc to run, in
// place of the one the app ships: for development, and for tests.
const EnvPath = "ZFLASHKIT_ZFC"

// The zfc this package is written for: the oldest version it runs, and the
// version of the SAP1 protocol it speaks. Version 0.2.0 is the first that
// names the camera model it found and checks the files of a flash itself.
const (
	MinVersion = "0.2.0"
	Protocol   = 1
)

// Program is the file name zfc has among the app's resources: the name of
// its own releases.
const Program = "ZFlashCli"

// ErrMissing is the error of Find when zfc is not where it should be.
var ErrMissing = errors.New("zfc is missing")

// Find returns where zfc is. resources is the app's resources directory,
// which holds it as bin/ZFlashCli; under `go run` and `go test` that
// directory is the project's own, where zfc is in the directory of its
// platform.
func Find(resources string) (string, error) {
	if path := os.Getenv(EnvPath); path != "" {
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("%w: %s=%s: %v", ErrMissing, EnvPath, path, err)
		}
		return path, nil
	}
	name := Program
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	shipped := filepath.Join(resources, "bin", name)
	for _, path := range []string{shipped, filepath.Join(resources, runtime.GOOS+"-"+runtime.GOARCH, "bin", name)} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("%w: not at %s (scripts/build-zfc.sh builds it)", ErrMissing, shipped)
}

// Version is what `zfc --version` says.
type Version struct {
	// Text is the whole line, as "ZFlashCli 0.2.0 (SAP1 v1)".
	Text string
	// Number is the version of zfc, as "0.2.0".
	Number string
	// Build is what a build that is not a release says after its number:
	// its channel and its commit, as "-dev+8ba6ae4f-dirty". It is "" for a
	// release.
	Build string
	// Protocol is the version of SAP1 it speaks.
	Protocol int
}

// The line is the program's name, which was "zfc" before 0.2.0, its version
// and the protocol.
var versionLine = regexp.MustCompile(`^\S+ (\d+(?:\.\d+)*)(\S*) \(SAP1 v(\d+)\)$`)

// ReadVersion asks the zfc at path for its version.
func ReadVersion(ctx context.Context, path string) (Version, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return Version{}, fmt.Errorf("zfc --version: %w", err)
	}
	return ParseVersion(strings.TrimSpace(string(out)))
}

// ParseVersion reads the line `zfc --version` prints.
func ParseVersion(line string) (Version, error) {
	m := versionLine.FindStringSubmatch(line)
	if m == nil {
		return Version{}, fmt.Errorf("zfc --version said %q", line)
	}
	protocol, _ := strconv.Atoi(m[3])
	return Version{Text: line, Number: m[1], Build: m[2], Protocol: protocol}, nil
}

// Check reports why this package cannot work with a zfc of version v, or
// nil when it can.
func (v Version) Check() error {
	if v.Protocol != Protocol {
		return fmt.Errorf("%s speaks SAP1 v%d, the app speaks v%d", v.Text, v.Protocol, Protocol)
	}
	if older(v.Number, MinVersion) {
		return fmt.Errorf("%s is older than %s, which the app needs", v.Text, MinVersion)
	}
	return nil
}

// older reports whether version a is older than version b, comparing the
// numbers between their dots.
func older(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

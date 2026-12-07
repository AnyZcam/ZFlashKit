// Command zfpub keeps the list of ZFlashCore builds the ZFlashKit server
// publishes, and signs it: see package catalog.
//
//	zfpub keygen -id c1 -out FILE          make a key; says its public half
//	zfpub core -camera ZR -version 0.2.0 -path cores/v0.2.0/NAME IMAGE
//	zfpub remove -camera ZR -version 0.2.0
//	zfpub list
//	zfpub sign -key FILE                   publish: number the list and sign it
//	zfpub verify -pub ID:KEY [-images DIR | -base URL]
//
// The list is two files of a folder (-dir, server/catalog when not given):
// payload.json, which is the list as it is read and edited, and
// catalog.json, which is the signed list the server hands out. A build is
// live once the signed list that names it is where the server takes it
// from, and its image is where its path says.
package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"zflashkit/internal/catalog"
	"zflashkit/internal/vers"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `usage: zfpub [-dir DIR] COMMAND

  keygen -id NAME -out FILE     make a key to sign the list with
  core -camera MODEL -version X.Y.Z -path cores/... [-file NAME] [-date DAY] IMAGE
                                add a build, or replace the one of that version
  remove -camera MODEL -version X.Y.Z
  list                          what the list holds
  sign -key FILE                number the list and sign it: catalog.json
  verify -pub NAME:KEY [-images DIR | -base URL]
                                check the signed list, and the images it names
`

func run(args []string, stdout, stderr io.Writer) int {
	global := flag.NewFlagSet("zfpub", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	dir := global.String("dir", filepath.Join("server", "catalog"), "")
	if err := global.Parse(args); err != nil || global.NArg() == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	command, rest := global.Arg(0), global.Args()[1:]
	var err error
	switch command {
	case "keygen":
		err = keygen(rest, stdout)
	case "core":
		err = addCore(*dir, rest, stdout)
	case "remove":
		err = remove(*dir, rest, stdout)
	case "list":
		err = list(*dir, stdout)
	case "sign":
		err = sign(*dir, rest, stdout, time.Now())
	case "verify":
		err = verify(*dir, rest, stdout)
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "zfpub "+command+":", err)
		if errors.Is(err, flag.ErrHelp) || errors.Is(err, errUsage) {
			return 2
		}
		return 1
	}
	return 0
}

var errUsage = errors.New("see zfpub without arguments")

func flags(name string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	return f
}

// load reads the list as it is edited, or an empty one where there is none
// yet.
func load(dir string) (catalog.Catalog, error) {
	c := catalog.Catalog{Schema: catalog.Schema}
	data, err := os.ReadFile(filepath.Join(dir, "payload.json"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("payload.json: %v", err)
	}
	return c, c.Validate()
}

func save(dir string, c catalog.Catalog) error {
	sort.SliceStable(c.Cores, func(i, j int) bool {
		a, b := c.Cores[i], c.Cores[j]
		if !strings.EqualFold(a.Camera, b.Camera) {
			return strings.ToLower(a.Camera) < strings.ToLower(b.Camera)
		}
		return vers.Compare(a.Version, b.Version) < 0
	})
	if c.Cores == nil {
		c.Cores = []catalog.Core{}
	}
	if err := c.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "payload.json"), append(data, '\n'), 0o644)
}

func keygen(args []string, stdout io.Writer) error {
	f := flags("keygen")
	id := f.String("id", "", "")
	out := f.String("out", "", "")
	if err := f.Parse(args); err != nil || *id == "" || *out == "" || f.NArg() != 0 {
		return fmt.Errorf("it takes -id NAME and -out FILE: %w", errUsage)
	}
	public, private, err := catalog.NewKey()
	if err != nil {
		return err
	}
	text := catalog.FormatPublic(*id, public)
	if _, err := catalog.ParsePublic(text); err != nil {
		return fmt.Errorf("%q is not a name for a key: letters, digits, hyphens", *id)
	}
	// The private half is written once, for its owner alone: a key that
	// is there is never written over.
	file, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(catalog.FormatPrivate(*id, private)); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "The private half is in %s: keep it, and a copy of it, where only you read them.\nThe public half, which the app carries:\n%s\n", *out, text)
	return nil
}

func addCore(dir string, args []string, stdout io.Writer) error {
	f := flags("core")
	camera := f.String("camera", "", "")
	version := f.String("version", "", "")
	path := f.String("path", "", "")
	name := f.String("file", "SAPPLED.BIN", "")
	date := f.String("date", "", "")
	if err := f.Parse(args); err != nil || *camera == "" || *version == "" || *path == "" || f.NArg() != 1 {
		return fmt.Errorf("it takes -camera, -version, -path and the image: %w", errUsage)
	}
	size, sum, err := digest(f.Arg(0))
	if err != nil {
		return err
	}
	if *date == "" {
		*date = time.Now().UTC().Format("2006-01-02")
	}
	c, err := load(dir)
	if err != nil {
		return err
	}
	core := catalog.Core{Camera: *camera, Version: *version, Date: *date, File: *name, Size: size, SHA256: sum, Path: *path}
	replaced := false
	for i, old := range c.Cores {
		if strings.EqualFold(old.Camera, core.Camera) && old.Version == core.Version {
			c.Cores[i], replaced = core, true
		}
	}
	if !replaced {
		c.Cores = append(c.Cores, core)
	}
	if err := save(dir, c); err != nil {
		return err
	}
	word := "added"
	if replaced {
		word = "replaced"
	}
	fmt.Fprintf(stdout, "%s %s %s: %d bytes, sha256 %s, at %s\nNot live yet: zfpub sign publishes the list.\n", word, core.Camera, core.Version, size, sum, core.Path)
	return nil
}

// digest returns the size of a file and its SHA-256.
func digest(path string) (int64, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer file.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(file, catalog.MaxImage+1))
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

func remove(dir string, args []string, stdout io.Writer) error {
	f := flags("remove")
	camera := f.String("camera", "", "")
	version := f.String("version", "", "")
	if err := f.Parse(args); err != nil || *camera == "" || *version == "" || f.NArg() != 0 {
		return fmt.Errorf("it takes -camera and -version: %w", errUsage)
	}
	c, err := load(dir)
	if err != nil {
		return err
	}
	kept := c.Cores[:0]
	for _, core := range c.Cores {
		if !strings.EqualFold(core.Camera, *camera) || core.Version != *version {
			kept = append(kept, core)
		}
	}
	if len(kept) == len(c.Cores) {
		return fmt.Errorf("the list has no %s %s", *camera, *version)
	}
	c.Cores = kept
	if err := save(dir, c); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "removed %s %s\nNot live yet: zfpub sign publishes the list.\n", *camera, *version)
	return nil
}

func list(dir string, stdout io.Writer) error {
	c, err := load(dir)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "serial %d, published %s, %d builds\n", c.Serial, orNever(c.Published), len(c.Cores))
	for _, core := range c.Cores {
		fmt.Fprintf(stdout, "%-6s %-8s %s  %7d bytes  %s  as %s\n", core.Camera, core.Version, core.Date, core.Size, core.Path, core.File)
	}
	if _, serial, err := signedSerial(dir); err == nil && serial != c.Serial {
		fmt.Fprintf(stdout, "The signed list is serial %d: the list has changed since, and zfpub sign publishes it.\n", serial)
	} else if errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(stdout, "There is no signed list yet: zfpub sign makes it.")
	}
	return nil
}

func orNever(s string) string {
	if s == "" {
		return "never"
	}
	return s
}

// signedSerial reads the serial of the signed list that is there, and what
// it holds, without asking who signed it: the tool only goes on from it.
func signedSerial(dir string) (catalog.Catalog, uint64, error) {
	data, err := os.ReadFile(filepath.Join(dir, "catalog.json"))
	if err != nil {
		return catalog.Catalog{}, 0, err
	}
	var file struct {
		Payload string `json:"payload"`
	}
	var c catalog.Catalog
	if err := json.Unmarshal(data, &file); err != nil {
		return c, 0, fmt.Errorf("catalog.json: %v", err)
	}
	payload, err := base64.StdEncoding.DecodeString(file.Payload)
	if err != nil {
		return c, 0, fmt.Errorf("catalog.json: %v", err)
	}
	if err := json.Unmarshal(payload, &c); err != nil {
		return c, 0, fmt.Errorf("catalog.json: %v", err)
	}
	return c, c.Serial, nil
}

func sign(dir string, args []string, stdout io.Writer, now time.Time) error {
	f := flags("sign")
	keyFile := f.String("key", "", "")
	if err := f.Parse(args); err != nil || *keyFile == "" || f.NArg() != 0 {
		return fmt.Errorf("it takes -key FILE: %w", errUsage)
	}
	text, err := os.ReadFile(*keyFile)
	if err != nil {
		return err
	}
	id, private, err := catalog.ParsePrivate(string(text))
	if err != nil {
		return fmt.Errorf("%s: %v", *keyFile, err)
	}
	c, err := load(dir)
	if err != nil {
		return err
	}
	// The number only goes up: past the list's own, and past the one that
	// was published last.
	serial := c.Serial
	if _, published, err := signedSerial(dir); err == nil && published > serial {
		serial = published
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	c.Serial, c.Published = serial+1, now.UTC().Format(time.RFC3339)
	signed, err := catalog.Sign(c, id, private)
	if err != nil {
		return err
	}
	if err := save(dir, c); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "catalog.json"), signed, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "signed serial %d with key %s: %d builds, in %s\n", c.Serial, id, len(c.Cores), filepath.Join(dir, "catalog.json"))
	return nil
}

type keyList []catalog.Key

func (k *keyList) String() string { return "" }
func (k *keyList) Set(text string) error {
	key, err := catalog.ParsePublic(text)
	if err != nil {
		return err
	}
	*k = append(*k, key)
	return nil
}

func verify(dir string, args []string, stdout io.Writer) error {
	f := flags("verify")
	var keys keyList
	f.Var(&keys, "pub", "")
	images := f.String("images", "", "")
	base := f.String("base", "", "")
	if err := f.Parse(args); err != nil || len(keys) == 0 || f.NArg() != 0 || (*images != "" && *base != "") {
		if err != nil {
			return fmt.Errorf("%v: %w", err, errUsage)
		}
		return fmt.Errorf("it takes -pub NAME:KEY, and -images DIR or -base URL: %w", errUsage)
	}
	data, err := os.ReadFile(filepath.Join(dir, "catalog.json"))
	if err != nil {
		return err
	}
	c, err := catalog.Open(data, keys)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "the signed list is good: serial %d, published %s, %d builds\n", c.Serial, orNever(c.Published), len(c.Cores))
	if edited, err := load(dir); err == nil && edited.Serial != c.Serial {
		fmt.Fprintf(stdout, "payload.json is serial %d: it is not what is signed\n", edited.Serial)
	}
	if *images == "" && *base == "" {
		return nil
	}
	failed := 0
	for _, core := range c.Cores {
		var size int64
		var sum string
		var err error
		if *images != "" {
			size, sum, err = digest(filepath.Join(*images, filepath.FromSlash(core.Path)))
		} else {
			size, sum, err = fetch(strings.TrimSuffix(*base, "/") + "/" + core.Path)
		}
		switch {
		case err != nil:
			fmt.Fprintf(stdout, "FAIL %s %s: %v\n", core.Camera, core.Version, err)
			failed++
		case size != core.Size || sum != core.SHA256:
			fmt.Fprintf(stdout, "FAIL %s %s: the image has %d bytes and sha256 %s, the list says %d and %s\n", core.Camera, core.Version, size, sum, core.Size, core.SHA256)
			failed++
		default:
			fmt.Fprintf(stdout, "ok   %s %s: %s\n", core.Camera, core.Version, core.Path)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d images are not what the list says", failed, len(c.Cores))
	}
	return nil
}

// fetch downloads an image, and returns its size and SHA-256.
func fetch(url string) (int64, string, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	res, err := client.Get(url)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("%s: %s", url, res.Status)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(res.Body, catalog.MaxImage+1))
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

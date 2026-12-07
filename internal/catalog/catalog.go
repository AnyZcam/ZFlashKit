// Package catalog is the list of ZFlashCore builds the ZFlashKit server
// publishes: which build goes on the memory card of which camera, and what
// its file must be.
//
// The list is signed. Whoever hands it over (the server, a cache, a mirror)
// can withhold it and cannot change it: the app takes a list only from a key
// it carries, and a ZFlashCore image only when it is the file the list
// describes. The app (package hub) reads the list; the publishing tool
// (cmd/zfpub) writes it.
package catalog

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"zflashkit/internal/vers"
)

// Schema is the version of the list's own format. A list of another schema
// is not read: a change old apps could not read gets an address of its own.
const Schema = 1

// MaxImage is the most a ZFlashCore image may weigh. The images are a few
// hundred kilobytes; a list that names more than this is not believed.
const MaxImage = 16 << 20

// Core is a ZFlashCore build.
type Core struct {
	// Camera is the camera model the build is for, as ZFlashCli names it:
	// "ZR", "Z8", "Z6III", "Zf", "Z5II", "Z9".
	Camera string `json:"camera"`
	// Version is the build's version, as "0.2.0". Its first two numbers
	// say which ZFlashCli, and so which app, it goes with.
	Version string `json:"version"`
	// Date is the day it was built, as "2026-12-07".
	Date string `json:"date"`
	// File is the name the image gets on the memory card: the camera
	// starts the first SAPPLED*.BIN it finds there.
	File string `json:"file"`
	// Size is the image's size in bytes, and SHA256 its SHA-256, in hex.
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	// Path is where the image is, under the server's address, as
	// "cores/v0.2.0/ZFlashCore-ZR.bin". The list names no host.
	Path string `json:"path"`
}

// Catalog is the list.
type Catalog struct {
	Schema int `json:"schema"`
	// Serial numbers the list: each one published has a higher number than
	// the one before, and an app does not go back to a lower one.
	Serial uint64 `json:"serial"`
	// Published is when it was signed, as "2026-12-10T09:00:00Z".
	Published string `json:"published"`
	Cores     []Core `json:"cores"`
}

// Key is a key the list may be signed with: the public half.
type Key struct {
	// ID names the key in the list's signatures, as "c1".
	ID     string
	Public ed25519.PublicKey
}

// The errors of Open.
var (
	// ErrFormat is a file that is not a signed list.
	ErrFormat = errors.New("not a signed catalogue")
	// ErrUnsigned is a list that carries no signature of a key the reader
	// trusts: it is not what was published, or it is from someone else.
	ErrUnsigned = errors.New("the catalogue is not signed by a key this app trusts")
	// ErrSchema is a list in a format this reader is too old for.
	ErrSchema = errors.New("the catalogue is in a newer format than this app reads")
)

// What is signed is the list's bytes with these words before them, so that
// a signature of a list is a signature of nothing else.
const signedContext = "zflashkit-catalog-v1\n"

// file is the list as it is published: its bytes, and who signed them.
type file struct {
	// Payload is the list as JSON, in base64: the bytes that are signed
	// are the ones that are read, whatever stands around them.
	Payload    string      `json:"payload"`
	Signatures []signature `json:"signatures"`
}

type signature struct {
	Key string `json:"key"`
	Sig string `json:"sig"`
}

// Sign returns the list as it is published, signed with a key.
func Sign(c Catalog, id string, private ed25519.PrivateKey) ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if !validID(id) {
		return nil, fmt.Errorf("%q is not a key's name", id)
	}
	payload, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	sig := ed25519.Sign(private, append([]byte(signedContext), payload...))
	out, err := json.MarshalIndent(file{
		Payload:    base64.StdEncoding.EncodeToString(payload),
		Signatures: []signature{{Key: id, Sig: base64.StdEncoding.EncodeToString(sig)}},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// Open reads a published list. It returns the list only when one of the
// keys signed it and it is one this reader can go by.
func Open(data []byte, keys []Key) (Catalog, error) {
	var f file
	if err := json.Unmarshal(data, &f); err != nil || f.Payload == "" {
		return Catalog{}, ErrFormat
	}
	payload, err := base64.StdEncoding.DecodeString(f.Payload)
	if err != nil {
		return Catalog{}, ErrFormat
	}
	if !signed(payload, f.Signatures, keys) {
		return Catalog{}, ErrUnsigned
	}
	// The schema is read first, and alone: a newer one may have what this
	// reader would take for a mistake.
	var head struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(payload, &head); err != nil {
		return Catalog{}, ErrFormat
	}
	if head.Schema != Schema {
		return Catalog{}, fmt.Errorf("%w: schema %d", ErrSchema, head.Schema)
	}
	var c Catalog
	if err := json.Unmarshal(payload, &c); err != nil {
		return Catalog{}, ErrFormat
	}
	if err := c.Validate(); err != nil {
		return Catalog{}, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	return c, nil
}

// signed reports whether one of the keys signed the payload.
func signed(payload []byte, sigs []signature, keys []Key) bool {
	message := append([]byte(signedContext), payload...)
	for _, s := range sigs {
		sig, err := base64.StdEncoding.DecodeString(s.Sig)
		if err != nil || len(sig) != ed25519.SignatureSize {
			continue
		}
		for _, k := range keys {
			if k.ID == s.Key && len(k.Public) == ed25519.PublicKeySize && ed25519.Verify(k.Public, message, sig) {
				return true
			}
		}
	}
	return false
}

// Validate reports what is wrong with a list, or nil: every build has to be
// one an app can find, fetch and check.
func (c Catalog) Validate() error {
	if c.Schema != Schema {
		return fmt.Errorf("schema %d, not %d", c.Schema, Schema)
	}
	if c.Published != "" {
		if _, err := time.Parse(time.RFC3339, c.Published); err != nil {
			return fmt.Errorf("published %q is not a time", c.Published)
		}
	}
	seen := map[string]bool{}
	for i, core := range c.Cores {
		if err := core.validate(); err != nil {
			return fmt.Errorf("build %d (%s %s): %v", i+1, core.Camera, core.Version, err)
		}
		key := strings.ToLower(core.Camera) + " " + core.Version
		if seen[key] {
			return fmt.Errorf("%s %s is listed twice", core.Camera, core.Version)
		}
		seen[key] = true
	}
	return nil
}

func (c Core) validate() error {
	switch {
	case !plain(c.Camera, 1, 32, "") || strings.ContainsAny(c.Camera, "./"):
		return fmt.Errorf("camera %q is not a model's name", c.Camera)
	case vers.Line(c.Version) == "" || !plain(c.Version, 1, 32, ""):
		return fmt.Errorf("version %q has not two numbers", c.Version)
	case c.Date != "" && !isDate(c.Date):
		return fmt.Errorf("date %q is not a day", c.Date)
	case !CardName(c.File):
		return fmt.Errorf("file %q is not a name the camera starts from", c.File)
	case c.Size <= 0 || c.Size > MaxImage:
		return fmt.Errorf("size %d is not that of an image", c.Size)
	case !isSHA256(c.SHA256):
		return fmt.Errorf("sha256 %q is not a SHA-256 in lower-case hex", c.SHA256)
	case !validPath(c.Path):
		return fmt.Errorf("path %q is not a path under cores/", c.Path)
	}
	return nil
}

// CardName reports whether a ZFlashCore image may have that name on a
// memory card: the camera starts the first file of the card's root whose
// name begins with SAPPLED and ends in .BIN, and cannot handle a name of
// more than 60 bytes.
func CardName(name string) bool {
	return len(name) <= 60 && strings.HasPrefix(name, "SAPPLED") && strings.HasSuffix(name, ".BIN") && plain(name, 11, 60, "")
}

// plain reports whether s is letters, digits, dots, hyphens, underscores
// and what extra allows, of a length between min and max.
func plain(s string, min, max int, extra string) bool {
	if len(s) < min || len(s) > max {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
		case strings.ContainsRune(extra, r):
		default:
			return false
		}
	}
	return true
}

func validID(id string) bool { return plain(id, 1, 16, "") && !strings.Contains(id, ".") }

// validPath reports whether a path is one under cores/ that leads nowhere
// else: parts of plain names, none of them a way up.
func validPath(path string) bool {
	parts := strings.Split(path, "/")
	if len(parts) < 2 || len(parts) > 6 || parts[0] != "cores" || len(path) > 200 {
		return false
	}
	for _, part := range parts {
		if !plain(part, 1, 100, "+") || strings.Trim(part, ".") == "" {
			return false
		}
	}
	return true
}

func isDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func isSHA256(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32 && s == strings.ToLower(s)
}

// Newest returns the newest build for a camera model among those of a
// line, as "0.2": the builds an app whose ZFlashCli is of that line works
// with. It reports false when the list has none.
func (c Catalog) Newest(camera, line string) (Core, bool) {
	var best Core
	found := false
	for _, core := range c.Cores {
		if !strings.EqualFold(core.Camera, camera) || vers.Line(core.Version) != line {
			continue
		}
		if !found || vers.Compare(core.Version, best.Version) > 0 || vers.Compare(core.Version, best.Version) == 0 && core.Date > best.Date {
			best, found = core, true
		}
	}
	return best, found
}

// Has reports whether the list has a build for a camera model at all, of
// any line: a camera with none is one ZFlashCore is not made for yet, and
// one with builds of other lines only needs another version of the app.
func (c Catalog) Has(camera string) bool {
	for _, core := range c.Cores {
		if strings.EqualFold(core.Camera, camera) {
			return true
		}
	}
	return false
}

// NewKey makes a key to sign lists with.
func NewKey() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

// The halves of a key as text: its name, a colon, and the key in base64.
// The private half says which it is, so that it is not handed out for the
// public one.
const privatePrefix = "zflashkit-catalog-private-key:"

// FormatPublic writes the public half of a key as text.
func FormatPublic(id string, public ed25519.PublicKey) string {
	return id + ":" + base64.StdEncoding.EncodeToString(public)
}

// ParsePublic reads the public half of a key from text.
func ParsePublic(text string) (Key, error) {
	id, encoded, ok := strings.Cut(strings.TrimSpace(text), ":")
	if strings.HasPrefix(strings.TrimSpace(text), privatePrefix) {
		return Key{}, errors.New("that is the private half of a key: it is not to be handed out")
	}
	public, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || !validID(id) || err != nil || len(public) != ed25519.PublicKeySize {
		return Key{}, errors.New("not a catalogue key: it is a name, a colon and 32 bytes in base64")
	}
	return Key{ID: id, Public: ed25519.PublicKey(public)}, nil
}

// FormatPrivate writes the private half of a key as text, for a file only
// its owner reads.
func FormatPrivate(id string, private ed25519.PrivateKey) string {
	return privatePrefix + id + ":" + base64.StdEncoding.EncodeToString(private.Seed()) + "\n"
}

// ParsePrivate reads the private half of a key from text.
func ParsePrivate(text string) (id string, private ed25519.PrivateKey, err error) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(text), privatePrefix)
	id, encoded, ok2 := strings.Cut(rest, ":")
	seed, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || !ok2 || !validID(id) || err != nil || len(seed) != ed25519.SeedSize {
		return "", nil, errors.New("not the private half of a catalogue key")
	}
	return id, ed25519.NewKeyFromSeed(seed), nil
}

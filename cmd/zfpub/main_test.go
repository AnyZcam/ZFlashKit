package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"zflashkit/internal/catalog"
)

// tool runs zfpub on a folder, and returns its exit code and what it said.
func tool(dir string, args ...string) (int, string) {
	var out bytes.Buffer
	code := run(append([]string{"-dir", dir}, args...), &out, &out)
	return code, out.String()
}

func must(t *testing.T, dir string, args ...string) string {
	t.Helper()
	code, out := tool(dir, args...)
	if code != 0 {
		t.Fatalf("zfpub %s: exit %d: %s", strings.Join(args, " "), code, out)
	}
	return out
}

func TestPublish(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "catalog")
	work := t.TempDir()
	keyFile := filepath.Join(work, "catalog.key")
	image := filepath.Join(work, "image.bin")
	if err := os.WriteFile(image, bytes.Repeat([]byte("ZFlashCore "), 27000), 0o644); err != nil {
		t.Fatal(err)
	}

	// A key: its private half in a file only its owner reads, never
	// written over; its public half said.
	out := must(t, dir, "keygen", "-id", "c1", "-out", keyFile)
	public := regexp.MustCompile(`(?m)^c1:\S+$`).FindString(out)
	if public == "" {
		t.Fatalf("keygen did not say the public half: %s", out)
	}
	// Windows keeps who may read a file with its folder, not in a mode.
	if info, err := os.Stat(keyFile); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("the key file: %v %v", info, err)
	}
	private, _ := os.ReadFile(keyFile)
	if strings.Contains(out, strings.TrimSpace(string(private))) {
		t.Error("keygen said the private half")
	}
	if code, _ := tool(dir, "keygen", "-id", "c1", "-out", keyFile); code == 0 {
		t.Error("a key was written over")
	}
	if again, _ := os.ReadFile(keyFile); !bytes.Equal(again, private) {
		t.Error("the key file changed")
	}

	// Nothing is signed before there is a list to sign, and nothing is
	// checked before it is signed.
	if code, _ := tool(dir, "verify", "-pub", public); code == 0 {
		t.Error("verify passed without a signed list")
	}

	must(t, dir, "core", "-camera", "ZR", "-version", "0.2.0", "-date", "2026-12-07", "-path", "cores/v0.2.0/ZFlashCore-ZR.bin", image)
	must(t, dir, "core", "-camera", "Zf", "-version", "0.2.0", "-date", "2026-12-07", "-path", "cores/v0.2.0/ZFlashCore-Zf.bin", "-file", "SAPPLED-ZF.BIN", image)
	if out := must(t, dir, "list"); !strings.Contains(out, "2 builds") || !strings.Contains(out, "no signed list yet") {
		t.Errorf("list before signing: %s", out)
	}

	out = must(t, dir, "sign", "-key", keyFile)
	if !strings.Contains(out, "serial 1") {
		t.Errorf("the first signing: %s", out)
	}
	key, err := catalog.ParsePublic(public)
	if err != nil {
		t.Fatal(err)
	}
	read := func() catalog.Catalog {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "catalog.json"))
		if err != nil {
			t.Fatal(err)
		}
		c, err := catalog.Open(data, []catalog.Key{key})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := read()
	if c.Serial != 1 || len(c.Cores) != 2 || c.Published == "" {
		t.Errorf("the signed list: %+v", c)
	}
	zr, ok := c.Newest("ZR", "0.2")
	if !ok || zr.Size != 297000 || zr.File != "SAPPLED.BIN" || zr.Path != "cores/v0.2.0/ZFlashCore-ZR.bin" || len(zr.SHA256) != 64 {
		t.Errorf("the ZR's build: %+v", zr)
	}
	if zf, _ := c.Newest("ZF", "0.2"); zf.File != "SAPPLED-ZF.BIN" {
		t.Errorf("the Zf's build: %+v", zf)
	}

	// The same version again replaces the build; the list is then ahead of
	// what is signed, until it is signed.
	must(t, dir, "core", "-camera", "zr", "-version", "0.2.0", "-date", "2026-12-08", "-path", "cores/v0.2.0/ZFlashCore-ZR.bin", image)
	must(t, dir, "core", "-camera", "ZR", "-version", "0.2.1", "-path", "cores/v0.2.1/ZFlashCore-ZR.bin", image)
	if got := read(); len(got.Cores) != 2 {
		t.Errorf("the signed list changed before it was signed: %+v", got)
	}
	must(t, dir, "sign", "-key", keyFile)
	c = read()
	if newest, _ := c.Newest("ZR", "0.2"); c.Serial != 2 || len(c.Cores) != 3 || newest.Version != "0.2.1" {
		t.Errorf("the second signing: %+v", c)
	}

	// The number never goes back, whatever the list that is edited says.
	var edited map[string]any
	data, _ := os.ReadFile(filepath.Join(dir, "payload.json"))
	json.Unmarshal(data, &edited)
	edited["serial"] = 0
	data, _ = json.Marshal(edited)
	os.WriteFile(filepath.Join(dir, "payload.json"), data, 0o644)
	must(t, dir, "sign", "-key", keyFile)
	if c = read(); c.Serial != 3 {
		t.Errorf("after the list's number was set back, the signed list is serial %d", c.Serial)
	}

	// The images, where their paths say: on disk, and on a server.
	images := t.TempDir()
	for _, core := range c.Cores {
		path := filepath.Join(images, filepath.FromSlash(core.Path))
		os.MkdirAll(filepath.Dir(path), 0o755)
		data, _ := os.ReadFile(image)
		os.WriteFile(path, data, 0o644)
	}
	if out := must(t, dir, "verify", "-pub", public, "-images", images); strings.Count(out, "ok ") != 3 {
		t.Errorf("verify of the images: %s", out)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(images)))
	defer server.Close()
	if out := must(t, dir, "verify", "-pub", public, "-base", server.URL+"/"); strings.Count(out, "ok ") != 3 {
		t.Errorf("verify over http: %s", out)
	}
	// One image is another file, one is not there.
	os.WriteFile(filepath.Join(images, "cores", "v0.2.1", "ZFlashCore-ZR.bin"), []byte("something else"), 0o644)
	os.Remove(filepath.Join(images, "cores", "v0.2.0", "ZFlashCore-Zf.bin"))
	for _, args := range [][]string{{"-images", images}, {"-base", server.URL}} {
		code, out := tool(dir, append([]string{"verify", "-pub", public}, args...)...)
		if code != 1 || strings.Count(out, "FAIL") != 2 || strings.Count(out, "ok ") != 1 {
			t.Errorf("verify %v of images that changed: exit %d: %s", args, code, out)
		}
	}
	// A list of another key is not this one's.
	other := filepath.Join(work, "other.key")
	otherPublic := regexp.MustCompile(`(?m)^c1:\S+$`).FindString(must(t, dir, "keygen", "-id", "c1", "-out", other))
	if code, out := tool(dir, "verify", "-pub", otherPublic); code != 1 || !strings.Contains(out, "not signed by a key") {
		t.Errorf("verify with another key: exit %d: %s", code, out)
	}
	// The private half is not taken for the public one.
	if code, _ := tool(dir, "verify", "-pub", strings.TrimSpace(string(private))); code == 0 {
		t.Error("verify took the private half of the key")
	}

	must(t, dir, "remove", "-camera", "zf", "-version", "0.2.0")
	if code, _ := tool(dir, "remove", "-camera", "Zf", "-version", "0.2.0"); code == 0 {
		t.Error("a build that is not listed was removed")
	}
	must(t, dir, "sign", "-key", keyFile)
	if c = read(); c.Serial != 4 || c.Has("Zf") || len(c.Cores) != 2 {
		t.Errorf("after the removal: %+v", c)
	}
}

func TestRefuses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "catalog")
	image := filepath.Join(t.TempDir(), "image.bin")
	os.WriteFile(image, []byte("an image"), 0o644)
	empty := filepath.Join(t.TempDir(), "empty.bin")
	os.WriteFile(empty, nil, 0o644)
	good := []string{"core", "-camera", "ZR", "-version", "0.2.0", "-path", "cores/v0.2.0/a.bin"}
	with := func(flag, value string) []string {
		args := append([]string{}, good...)
		for i := range args {
			if args[i] == flag {
				args[i+1] = value
				return append(args, image)
			}
		}
		return append(append(args, flag, value), image)
	}
	cases := map[string]struct {
		args []string
		exit int
	}{
		"no command":                        {nil, 2},
		"a command there is not":            {[]string{"publish"}, 2},
		"core without an image":             {good, 2},
		"core without a camera":             {[]string{"core", "-version", "0.2.0", "-path", "cores/a.bin", image}, 2},
		"an image that is not there":        {append(append([]string{}, good...), filepath.Join(t.TempDir(), "missing.bin")), 1},
		"an empty image":                    {append(append([]string{}, good...), empty), 1},
		"a path that goes up":               {with("-path", "cores/../a.bin"), 1},
		"a path elsewhere":                  {with("-path", "https://example.com/a.bin"), 1},
		"a name the camera skips":           {with("-file", "CORE.BIN"), 1},
		"a version of one number":           {with("-version", "2"), 1},
		"a date that is none":               {with("-date", "tomorrow"), 1},
		"sign without a key":                {[]string{"sign"}, 2},
		"sign with a key that is not there": {[]string{"sign", "-key", filepath.Join(t.TempDir(), "none.key")}, 1},
		"sign with a file that is no key":   {[]string{"sign", "-key", image}, 1},
		"verify without a key":              {[]string{"verify"}, 2},
		"verify with a key that is none":    {[]string{"verify", "-pub", "c1:nonsense"}, 2},
		"keygen without a file":             {[]string{"keygen", "-id", "c1"}, 2},
		"keygen with a name that is none":   {[]string{"keygen", "-id", "c 1", "-out", filepath.Join(t.TempDir(), "k")}, 1},
	}
	for name, c := range cases {
		if code, out := tool(dir, c.args...); code != c.exit {
			t.Errorf("%s: exit %d, want %d: %s", name, code, c.exit, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "payload.json")); err == nil {
		t.Error("a refused build left a list behind")
	}
}

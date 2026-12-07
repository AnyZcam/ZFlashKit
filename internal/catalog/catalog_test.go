package catalog

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const sum = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func core(camera, version, date string) Core {
	return Core{Camera: camera, Version: version, Date: date, File: "SAPPLED.BIN", Size: 301234, SHA256: sum,
		Path: "cores/v" + version + "/ZFlashCore-" + camera + ".bin"}
}

func list(cores ...Core) Catalog {
	return Catalog{Schema: Schema, Serial: 7, Published: "2026-12-10T09:00:00Z", Cores: cores}
}

func keys(t *testing.T) (Key, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return Key{ID: "c1", Public: public}, private
}

// raw signs any payload, as Sign would a list: for lists Sign refuses.
func raw(payload []byte, id string, private ed25519.PrivateKey) []byte {
	sig := ed25519.Sign(private, append([]byte(signedContext), payload...))
	out, _ := json.Marshal(file{Payload: base64.StdEncoding.EncodeToString(payload),
		Signatures: []signature{{Key: id, Sig: base64.StdEncoding.EncodeToString(sig)}}})
	return out
}

func TestSignAndOpen(t *testing.T) {
	key, private := keys(t)
	want := list(core("ZR", "0.2.0", "2026-12-07"), core("Zf", "0.2.1", "2026-12-08"))
	data, err := Sign(want, key.ID, private)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(data, []Key{key})
	if err != nil {
		t.Fatal(err)
	}
	if got.Serial != 7 || len(got.Cores) != 2 || got.Cores[1] != want.Cores[1] || got.Published != want.Published {
		t.Errorf("got %+v", got)
	}
	// A reader with several keys takes the list of any of them.
	other, _ := keys(t)
	other.ID = "c0"
	if _, err := Open(data, []Key{other, key}); err != nil {
		t.Errorf("with two keys: %v", err)
	}
}

func TestOpenRefuses(t *testing.T) {
	key, private := keys(t)
	stranger, strangerPrivate := keys(t)
	good := list(core("ZR", "0.2.0", "2026-12-07"))
	data, err := Sign(good, key.ID, private)
	if err != nil {
		t.Fatal(err)
	}
	change := func(fn func(f *file)) []byte {
		var f file
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		fn(&f)
		out, _ := json.Marshal(f)
		return out
	}
	payload := func(c Catalog) []byte {
		b, _ := json.Marshal(c)
		return b
	}
	bad := good
	bad.Cores = []Core{core("ZR", "0.2.0", "2026-12-07")}
	bad.Cores[0].Path = "cores/../../etc/passwd"
	newer, _ := json.Marshal(map[string]any{"schema": 2, "serial": 9, "things": []string{"another shape"}})

	cases := []struct {
		name string
		data []byte
		keys []Key
		want error
	}{
		{"not JSON", []byte("<html>"), []Key{key}, ErrFormat},
		{"JSON of another kind", []byte(`{"cores": []}`), []Key{key}, ErrFormat},
		{"payload not base64", change(func(f *file) { f.Payload = "!!!" }), []Key{key}, ErrFormat},
		{"signed by a stranger", raw(payload(good), "c1", strangerPrivate), []Key{key}, ErrUnsigned},
		{"a reader without keys", data, nil, ErrUnsigned},
		{"a reader with another key", data, []Key{stranger}, ErrUnsigned},
		{"the key under another name", data, []Key{{ID: "c2", Public: key.Public}}, ErrUnsigned},
		{"no signature", change(func(f *file) { f.Signatures = nil }), []Key{key}, ErrUnsigned},
		{"a signature cut short", change(func(f *file) { f.Signatures[0].Sig = f.Signatures[0].Sig[:20] }), []Key{key}, ErrUnsigned},
		{"the list changed after signing", change(func(f *file) {
			c := good
			c.Cores = []Core{core("ZR", "0.2.0", "2026-12-07")}
			c.Cores[0].SHA256 = strings.Repeat("0", 64)
			f.Payload = base64.StdEncoding.EncodeToString(payload(c))
		}), []Key{key}, ErrUnsigned},
		{"a signature without its context", func() []byte {
			p := payload(good)
			out, _ := json.Marshal(file{Payload: base64.StdEncoding.EncodeToString(p),
				Signatures: []signature{{Key: "c1", Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(private, p))}}})
			return out
		}(), []Key{key}, ErrUnsigned},
		{"a newer schema, rightly signed", raw(newer, "c1", private), []Key{key}, ErrSchema},
		{"a build that leads elsewhere, rightly signed", raw(payload(bad), "c1", private), []Key{key}, ErrFormat},
		{"signed bytes that are no list", raw([]byte("hello"), "c1", private), []Key{key}, ErrFormat},
	}
	for _, c := range cases {
		if _, err := Open(c.data, c.keys); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

func TestValidate(t *testing.T) {
	ok := core("ZR", "0.2.0", "2026-12-07")
	with := func(fn func(c *Core)) Catalog {
		c := ok
		fn(&c)
		return list(c)
	}
	bad := map[string]Catalog{
		"another schema":               {Schema: 2},
		"a time that is none":          {Schema: Schema, Published: "yesterday"},
		"no camera":                    with(func(c *Core) { c.Camera = "" }),
		"a camera with a slash":        with(func(c *Core) { c.Camera = "Z/R" }),
		"a version of one number":      with(func(c *Core) { c.Version = "2" }),
		"a date that is none":          with(func(c *Core) { c.Date = "07.12.2026" }),
		"a name the camera skips":      with(func(c *Core) { c.File = "ZFLASHCORE.BIN" }),
		"a name too long for a camera": with(func(c *Core) { c.File = "SAPPLED-" + strings.Repeat("X", 60) + ".BIN" }),
		"a name with a space":          with(func(c *Core) { c.File = "SAPPLED 2.BIN" }),
		"no size":                      with(func(c *Core) { c.Size = 0 }),
		"a size no image has":          with(func(c *Core) { c.Size = MaxImage + 1 }),
		"a short checksum":             with(func(c *Core) { c.SHA256 = "abc" }),
		"a checksum in capitals":       with(func(c *Core) { c.SHA256 = strings.ToUpper(sum) }),
		"a path with a host":           with(func(c *Core) { c.Path = "https://example.com/cores/a.bin" }),
		"a path from the root":         with(func(c *Core) { c.Path = "/cores/a.bin" }),
		"a path that goes up":          with(func(c *Core) { c.Path = "cores/../a.bin" }),
		"a path outside cores":         with(func(c *Core) { c.Path = "plugins/a.bin" }),
		"a path with a query":          with(func(c *Core) { c.Path = "cores/a.bin?x=1" }),
		"the folder alone":             with(func(c *Core) { c.Path = "cores" }),
		"a build listed twice":         list(ok, core("zr", "0.2.0", "2026-12-09")),
	}
	for name, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	good := []Catalog{
		list(),
		list(ok, core("ZR", "0.2.1", ""), core("Z6III", "0.2.0", "2026-12-07")),
		with(func(c *Core) { c.File = "SAPPLED-ZFLASHCORE-ZR.BIN"; c.Path = "cores/zr-0.2.0/SAPPLED.BIN" }),
	}
	for i, c := range good {
		if err := c.Validate(); err != nil {
			t.Errorf("good list %d: %v", i, err)
		}
	}
	key, private := keys(t)
	if _, err := Sign(bad["no size"], key.ID, private); err == nil {
		t.Error("a list with a build of no size was signed")
	}
	if _, err := Sign(list(ok), "not a name!", private); err == nil {
		t.Error("a list was signed under a name that is none")
	}
}

func TestNewest(t *testing.T) {
	c := list(
		core("ZR", "0.2.0", "2026-12-07"), core("ZR", "0.2.9", "2026-12-20"), core("ZR", "0.2.10", "2026-12-21"),
		core("ZR", "0.3.0", "2027-01-05"), core("ZR", "0.1.0", "2026-12-03"),
		core("Zf", "0.2.0", "2026-12-07"), core("Z8", "0.3.0", "2027-01-05"),
	)
	cases := []struct {
		camera, line, want string
	}{
		{"ZR", "0.2", "0.2.10"}, {"zr", "0.2", "0.2.10"}, {"ZR", "0.3", "0.3.0"}, {"ZR", "0.1", "0.1.0"},
		{"ZF", "0.2", "0.2.0"}, {"Zf", "0.2", "0.2.0"},
		{"ZR", "0.4", ""}, {"Z8", "0.2", ""}, {"Z9", "0.2", ""}, {"", "0.2", ""}, {"ZR", "", ""},
	}
	for _, k := range cases {
		got, found := c.Newest(k.camera, k.line)
		if found != (k.want != "") || got.Version != k.want {
			t.Errorf("Newest(%q, %q) = %q %v, want %q", k.camera, k.line, got.Version, found, k.want)
		}
	}
	if !c.Has("Z8") || !c.Has("zf") || c.Has("Z9") || c.Has("") {
		t.Error("Has is wrong about a camera")
	}
}

func TestKeysAsText(t *testing.T) {
	key, private := keys(t)
	back, err := ParsePublic(FormatPublic(key.ID, key.Public) + "\n")
	if err != nil || back.ID != key.ID || !back.Public.Equal(key.Public) {
		t.Errorf("the public half: %+v %v", back, err)
	}
	id, again, err := ParsePrivate(FormatPrivate("c1", private))
	if err != nil || id != "c1" || !again.Equal(private) {
		t.Errorf("the private half: %q %v", id, err)
	}
	// The private half is not taken where the public one belongs.
	if _, err := ParsePublic(FormatPrivate("c1", private)); err == nil || !strings.Contains(err.Error(), "private") {
		t.Errorf("the private half was taken for the public one: %v", err)
	}
	for _, text := range []string{"", "c1", "c1:", "c1:AAAA", ":" + base64.StdEncoding.EncodeToString(key.Public), "a b:" + base64.StdEncoding.EncodeToString(key.Public)} {
		if _, err := ParsePublic(text); err == nil {
			t.Errorf("%q was taken for a key", text)
		}
	}
	if _, _, err := ParsePrivate(FormatPublic(key.ID, key.Public)); err == nil {
		t.Error("the public half was taken for the private one")
	}
}

func TestCardName(t *testing.T) {
	for name, want := range map[string]bool{
		"SAPPLED.BIN": true, "SAPPLED-ZFLASHCORE-ZR.BIN": true, "SAPPLED_0.2.0.BIN": true,
		"SAPPLED.bin": false, "sappled.BIN": false, "ZFLASHCORE.BIN": false, "SAPPLED": false,
		"SAPPLED/x.BIN": false,
		// Sixty bytes is the most a camera handles.
		"SAPPLED-" + strings.Repeat("A", 48) + ".BIN": true, "SAPPLED-" + strings.Repeat("A", 49) + ".BIN": false,
	} {
		if got := CardName(name); got != want {
			t.Errorf("CardName(%q) = %v, want %v", name, got, want)
		}
	}
}

package hub

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"zflashkit/internal/backend"
	"zflashkit/internal/catalog"
)

// site is a pretend server: what it hands out for each path, and what it
// was asked for.
type site struct {
	*httptest.Server
	mu    sync.Mutex
	files map[string][]byte
	asked []string
	agent string
	// slow makes it send an image a little at a time, and wait in between.
	slow time.Duration
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{files: map[string][]byte{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, r.URL.Path)
		s.agent = r.Header.Get("User-Agent")
		data, ok := s.files[r.URL.Path]
		slow := s.slow
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		if slow == 0 {
			w.Write(data)
			return
		}
		for len(data) > 0 {
			n := min(len(data), 4096)
			if _, err := w.Write(data[:n]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			data = data[n:]
			time.Sleep(slow)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *site) put(path string, data []byte) {
	s.mu.Lock()
	s.files[path] = data
	s.mu.Unlock()
}

func (s *site) count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, p := range s.asked {
		if p == path {
			n++
		}
	}
	return n
}

// world is a pretend server with a signed list on it, and a client of it.
type world struct {
	t       *testing.T
	site    *site
	key     catalog.Key
	private ed25519.PrivateKey
	client  *Client
	said    []string
	images  map[string][]byte
}

func newWorld(t *testing.T) *world {
	t.Helper()
	public, private, err := catalog.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, site: newSite(t), key: catalog.Key{ID: "t1", Public: public}, private: private, images: map[string][]byte{}}
	w.client = w.newClient(t.TempDir())
	return w
}

// newClient is another run of the app, with the folder it keeps things in.
func (w *world) newClient(dir string) *Client {
	return &Client{Base: w.site.URL, Keys: []catalog.Key{w.key}, Dir: dir, Version: "0.2.0", App: "0.2.0",
		Log: func(m string) { w.said = append(w.said, m) }}
}

// build makes an image for a camera, puts it on the server, and returns
// its entry of the list.
func (w *world) build(camera, version string) catalog.Core {
	image := bytes.Repeat([]byte(camera+" "+version+" "), 9000)
	sum := sha256.Sum256(image)
	core := catalog.Core{Camera: camera, Version: version, Date: "2026-12-07", File: "SAPPLED.BIN", Size: int64(len(image)),
		SHA256: hex.EncodeToString(sum[:]), Path: "cores/v" + version + "/ZFlashCore-" + camera + ".bin"}
	w.site.put("/"+core.Path, image)
	w.images[core.Path] = image
	return core
}

// publish signs a list and puts it on the server.
func (w *world) publish(serial uint64, cores ...catalog.Core) {
	w.t.Helper()
	data, err := catalog.Sign(catalog.Catalog{Schema: catalog.Schema, Serial: serial, Published: "2026-12-10T09:00:00Z", Cores: cores}, w.key.ID, w.private)
	if err != nil {
		w.t.Fatal(err)
	}
	w.site.put("/catalog/v1/catalog.json", data)
}

// forget makes the client ask the server for its list again, as it does
// after a while.
func (w *world) forget(c *Client) {
	c.mu.Lock()
	c.list = nil
	c.mu.Unlock()
}

func TestDownload(t *testing.T) {
	w := newWorld(t)
	zr := w.build("ZR", "0.2.0")
	w.publish(1, zr, w.build("Zf", "0.2.0"), w.build("ZR", "0.1.0"))
	ctx := context.Background()

	var seen []int
	path, err := w.client.DownloadOS(ctx, "ZR", func(p int) { seen = append(seen, p) })
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, w.images[zr.Path]) || filepath.Base(path) != "SAPPLED.BIN" {
		t.Errorf("the image at %s is not the one of the list", path)
	}
	if len(seen) < 2 || seen[len(seen)-1] != 100 {
		t.Errorf("progress: %v", seen)
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] < seen[i-1] {
			t.Errorf("progress went back: %v", seen)
		}
	}
	if w.site.agent != "ZFlashKit/0.2.0" {
		t.Errorf("the app said it is %q", w.site.agent)
	}
	// Nothing of a download in progress is left beside the image.
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.part")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}

	// The next card needs no download, and neither does the next run of
	// the app, which asks for the list and finds its image kept.
	again, err := w.client.DownloadOS(ctx, "zr", nil)
	if err != nil || again != path || w.site.count("/"+zr.Path) != 1 || w.site.count("/catalog/v1/catalog.json") != 1 {
		t.Errorf("the second card: %v, asked %v", err, w.site.asked)
	}
	next := w.newClient(w.client.Dir)
	if p, err := next.DownloadOS(ctx, "ZR", nil); err != nil || p != path || w.site.count("/"+zr.Path) != 1 {
		t.Errorf("the next run: %q %v", p, err)
	}

	// The model as the app names it finds the build ZFlashCli names.
	if p, err := w.client.DownloadOS(ctx, "ZF", nil); err != nil || !strings.Contains(p, "SAPPLED.BIN") {
		t.Errorf("the Zf: %q %v", p, err)
	}

	// A kept image that was damaged on the disk is fetched again.
	os.WriteFile(path, []byte("damaged"), 0o644)
	if _, err := w.client.DownloadOS(ctx, "ZR", nil); err != nil || w.site.count("/"+zr.Path) != 2 {
		t.Errorf("after the kept image was damaged: %v", err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, w.images[zr.Path]) {
		t.Error("the damaged image was not replaced")
	}
}

func TestWhichBuild(t *testing.T) {
	w := newWorld(t)
	w.publish(1, w.build("ZR", "0.2.0"), w.build("ZR", "0.2.3"), w.build("ZR", "0.3.0"), w.build("Z8", "0.3.0"), w.build("Z9", "0.1.0"))
	ctx := context.Background()
	if core, err := w.client.Newest(ctx, "ZR"); err != nil || core.Version != "0.2.3" {
		t.Errorf("the ZR: %+v %v", core, err)
	}
	// Builds from after the app alone: a newer app goes with them.
	if _, err := w.client.DownloadOS(ctx, "Z8", nil); !errors.Is(err, backend.ErrAppOld) {
		t.Errorf("the Z8, with builds from after the app: %v", err)
	}
	// Builds from before it alone, or none: there is none to take.
	if _, err := w.client.DownloadOS(ctx, "Z9", nil); !errors.Is(err, backend.ErrNoBuild) {
		t.Errorf("the Z9, with builds from before the app: %v", err)
	}
	if _, err := w.client.DownloadOS(ctx, "Z50II", nil); !errors.Is(err, backend.ErrNoBuild) {
		t.Errorf("a camera without builds: %v", err)
	}
}

func TestNotBelieved(t *testing.T) {
	ctx := context.Background()

	t.Run("a list of another key", func(t *testing.T) {
		w := newWorld(t)
		_, stranger, _ := catalog.NewKey()
		data, _ := catalog.Sign(catalog.Catalog{Schema: catalog.Schema, Serial: 9, Cores: []catalog.Core{w.build("ZR", "0.2.0")}}, "t1", stranger)
		w.site.put("/catalog/v1/catalog.json", data)
		if _, err := w.client.DownloadOS(ctx, "ZR", nil); !errors.Is(err, backend.ErrUntrusted) {
			t.Errorf("got %v", err)
		}
	})

	t.Run("something that is no list", func(t *testing.T) {
		w := newWorld(t)
		w.site.put("/catalog/v1/catalog.json", []byte("<html>Sign in to the hotel's network</html>"))
		if _, err := w.client.DownloadOS(ctx, "ZR", nil); !errors.Is(err, backend.ErrUntrusted) {
			t.Errorf("got %v", err)
		}
	})

	t.Run("an image that is another file", func(t *testing.T) {
		w := newWorld(t)
		zr := w.build("ZR", "0.2.0")
		w.publish(1, zr)
		changed := append([]byte{}, w.images[zr.Path]...)
		changed[100] ^= 1
		for name, image := range map[string][]byte{
			"a byte changed": changed,
			"cut short":      w.images[zr.Path][:5000],
			"with more":      append(append([]byte{}, w.images[zr.Path]...), "more"...),
			"much more":      bytes.Repeat([]byte("x"), 3*len(changed)),
		} {
			w.site.put("/"+zr.Path, image)
			_, err := w.client.DownloadOS(ctx, "ZR", nil)
			if !errors.Is(err, backend.ErrDamaged) {
				t.Errorf("%s: got %v", name, err)
			}
			if left, _ := filepath.Glob(filepath.Join(w.client.Dir, "cores", "*", "*")); len(left) != 0 {
				t.Errorf("%s: left behind %v", name, left)
			}
		}
		// The right file, after all that: taken.
		w.site.put("/"+zr.Path, w.images[zr.Path])
		if _, err := w.client.DownloadOS(ctx, "ZR", nil); err != nil {
			t.Errorf("the right image afterwards: %v", err)
		}
	})

	t.Run("an older list than the one seen", func(t *testing.T) {
		w := newWorld(t)
		old, newer := w.build("ZR", "0.2.0"), w.build("ZR", "0.2.1")
		w.publish(5, old, newer)
		if core, err := w.client.Newest(ctx, "ZR"); err != nil || core.Version != "0.2.1" {
			t.Fatalf("%+v %v", core, err)
		}
		// Someone hands out the list from before, rightly signed, to
		// offer the build from before.
		w.publish(4, old)
		w.forget(w.client)
		if core, err := w.client.Newest(ctx, "ZR"); err != nil || core.Version != "0.2.1" {
			t.Errorf("after an older list was handed out: %+v %v", core, err)
		}
		// The next run of the app does not take it either.
		if core, err := w.newClient(w.client.Dir).Newest(ctx, "ZR"); err != nil || core.Version != "0.2.1" {
			t.Errorf("the next run: %+v %v", core, err)
		}
		// A run that has seen nothing has nothing to go by but the list.
		if core, err := w.newClient(t.TempDir()).Newest(ctx, "ZR"); err != nil || core.Version != "0.2.0" {
			t.Errorf("a run that has seen none: %+v %v", core, err)
		}
		said := strings.Join(w.said, "\n")
		if !strings.Contains(said, "older (serial 4)") {
			t.Errorf("the log does not say so: %s", said)
		}
		// A list of a later number is taken again.
		w.publish(6, old)
		w.forget(w.client)
		if core, err := w.client.Newest(ctx, "ZR"); err != nil || core.Version != "0.2.0" {
			t.Errorf("a newer list that withdraws a build: %+v %v", core, err)
		}
	})

	t.Run("a list that does not verify, with one kept", func(t *testing.T) {
		w := newWorld(t)
		w.publish(2, w.build("ZR", "0.2.0"))
		if _, err := w.client.DownloadOS(ctx, "ZR", nil); err != nil {
			t.Fatal(err)
		}
		w.site.put("/catalog/v1/catalog.json", []byte(`{"payload":"e30=","signatures":[]}`))
		w.forget(w.client)
		if _, err := w.client.DownloadOS(ctx, "ZR", nil); err != nil {
			t.Errorf("the kept list did not stand in: %v", err)
		}
	})
}

func TestWithoutNetwork(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	zr := w.build("ZR", "0.2.0")
	w.publish(1, zr, w.build("Zf", "0.2.0"))
	path, err := w.client.DownloadOS(ctx, "ZR", nil)
	if err != nil {
		t.Fatal(err)
	}
	w.site.Close()

	// The list and the image that were kept are all that is needed.
	next := w.newClient(w.client.Dir)
	if p, err := next.DownloadOS(ctx, "ZR", nil); err != nil || p != path {
		t.Errorf("the kept image, without a network: %q %v", p, err)
	}
	// An image that was not kept cannot be had.
	if _, err := next.DownloadOS(ctx, "Zf", nil); !errors.Is(err, backend.ErrOffline) {
		t.Errorf("an image that was not kept: %v", err)
	}
	// And an app that has kept nothing has nothing to go by.
	if _, err := w.newClient(t.TempDir()).DownloadOS(ctx, "ZR", nil); !errors.Is(err, backend.ErrOffline) {
		t.Errorf("an app that kept nothing: %v", err)
	}
	if _, err := next.LatestRelease(ctx); err == nil {
		t.Error("a release was found without a network")
	}
}

func TestCancelled(t *testing.T) {
	w := newWorld(t)
	zr := w.build("ZR", "0.2.0")
	w.publish(1, zr)
	w.site.mu.Lock()
	w.site.slow = 20 * time.Millisecond
	w.site.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{}, 1)
	go func() {
		<-started
		cancel()
	}()
	_, err := w.client.DownloadOS(ctx, "ZR", func(p int) {
		select {
		case started <- struct{}{}:
		default:
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a download that was stopped: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(w.client.Dir, "cores", "*", "*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestLatestRelease(t *testing.T) {
	w := newWorld(t)
	manifest, page := target()
	w.site.put("/zflashkit/"+manifest, []byte(`{"version":"0.3.1","notes":"x","url":"https://example.invalid/a.tar.gz","size":1,"signature":"s"}`))
	release, err := w.client.LatestRelease(context.Background())
	if err != nil || release.Version != "0.3.1" || release.URL != w.site.URL+"/zflashkit/latest/"+page {
		t.Errorf("%+v %v", release, err)
	}
	w.site.put("/zflashkit/"+manifest, []byte(`{"version":"soon"}`))
	if _, err := w.client.LatestRelease(context.Background()); err == nil {
		t.Error("a release without a version was taken")
	}
}

func TestSettings(t *testing.T) {
	public, _, _ := catalog.NewKey()
	key := catalog.FormatPublic("t1", public)
	cases := []struct {
		name, server, key string
		base              string
		keys              int
		fails             bool
	}{
		{name: "nothing set", base: Address, keys: len(trusted)},
		{name: "a server on this computer, with its key", server: "http://127.0.0.1:8787/", key: key, base: "http://127.0.0.1:8787", keys: len(trusted) + 1},
		{name: "localhost", server: "http://localhost:8787", key: key, base: "http://localhost:8787", keys: len(trusted) + 1},
		// A key of the environment is for a server on this computer only.
		{name: "a key for the real server", key: key, base: Address, keys: len(trusted)},
		{name: "a key for a server elsewhere", server: "https://example.com", key: key, base: "https://example.com", keys: len(trusted)},
		{name: "plain http elsewhere", server: "http://example.com", fails: true},
		{name: "no address", server: "dl.anyz.cam", fails: true},
		{name: "a key that is none", server: "http://127.0.0.1:1", key: "t1:nonsense", fails: true},
	}
	for _, c := range cases {
		t.Setenv(EnvServer, c.server)
		t.Setenv(EnvKey, c.key)
		base, keys, err := Settings()
		if (err != nil) != c.fails || (!c.fails && (base != c.base || len(keys) != c.keys)) {
			t.Errorf("%s: %q, %d keys, %v", c.name, base, len(keys), err)
		}
	}
}

func TestUpdates(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	u := Updates{Client: w.client}
	if _, err := u.Manifest(ctx, false); err == nil {
		t.Error("a manifest where there is none")
	}
	// One architecture's update file stands in where there is none for both.
	if runtime.GOOS == "darwin" {
		w.site.put("/zflashkit/update-darwin-"+runtime.GOARCH+".json", []byte(`{"version":"0.2.1"}`))
		body, err := u.Manifest(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(body)
		body.Close()
		if string(data) != `{"version":"0.2.1"}` {
			t.Errorf("the manifest: %s", data)
		}
	}
	manifest, _ := target()
	w.site.put("/zflashkit/"+manifest, []byte(`{"version":"0.2.2"}`))
	body, err := u.Manifest(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(body)
	body.Close()
	if string(data) != `{"version":"0.2.2"}` {
		t.Errorf("the manifest: %s", data)
	}

	// The files are named at the app's own address, and asked of this
	// server; nothing else is opened.
	w.site.put("/zflashkit/zflashkit-0.2.2-darwin-universal.tar.gz", []byte("the archive"))
	body, err = u.Open(ctx, Address+"/zflashkit/zflashkit-0.2.2-darwin-universal.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(body)
	body.Close()
	if string(data) != "the archive" {
		t.Errorf("the archive: %s", data)
	}
	for _, url := range []string{
		"https://example.com/zflashkit/zflashkit-0.2.2-darwin-universal.tar.gz",
		Address + "/zflashkit/",
		Address + "/zflashkit/../catalog/v1/catalog.json",
		Address + "/cores/v0.2.0/ZFlashCore-ZR.bin",
		"file:///etc/passwd",
	} {
		if body, err := u.Open(ctx, url); err == nil {
			body.Close()
			t.Errorf("%s was opened", url)
		}
	}
}

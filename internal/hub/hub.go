// Package hub is the ZFlashKit server as the app reaches it: the real
// backend.Server.
//
// The server hands out two things the app goes by: a signed list of the
// ZFlashCore builds (package catalog), and the images the list names. The
// app believes neither as it comes. The list has to be signed by a key the
// app carries and may not be older than one it has seen; an image has to
// be the file the list describes, byte for byte. What passed is kept, so
// that the next memory card needs no download and a computer without a
// network still has what it had.
package hub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"zflashkit/internal/backend"
	"zflashkit/internal/catalog"
	"zflashkit/internal/vers"
)

// Address is where the ZFlashKit server is.
const Address = "https://dl.anyz.cam"

// How long a list that was read stands in for the server's, and how long
// the server is waited for.
const (
	listAge     = 5 * time.Minute
	listTimeout = 20 * time.Second
	fileTimeout = 5 * time.Minute
	maxList     = 1 << 20
)

// Client talks to the server.
type Client struct {
	// Base is the server's address, without a slash at its end.
	Base string
	// Keys are the keys the list of builds may be signed with.
	Keys []catalog.Key
	// Dir is the folder the client keeps the list and the images in.
	Dir string
	// Version is the version of the ZFlashCli the app carries: the builds
	// the app takes are those of its line. App is the app's own version.
	Version string
	App     string
	// Log hears what the client did, for the app's log.
	Log func(message string)
	// HTTP is the client to ask with; http.DefaultClient when nil.
	HTTP *http.Client

	mu sync.Mutex
	// list is the list read last in this run, and at when.
	list *catalog.Catalog
	at   time.Time
}

func (c *Client) say(format string, a ...any) {
	if c.Log != nil {
		c.Log(fmt.Sprintf(format, a...))
	}
}

// get asks the server for a path.
func (c *Client) get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(c.Base, "/")+"/"+path, nil)
	if err != nil {
		return nil, err
	}
	// The app says what it is, and nothing of who runs it.
	req.Header.Set("User-Agent", "ZFlashKit/"+c.App)
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: %s", path, res.Status)
	}
	return res, nil
}

func (c *Client) listFile() string { return filepath.Join(c.Dir, "catalog.json") }

// kept reads the list kept from before, if it is still one the app takes.
func (c *Client) kept() (catalog.Catalog, bool) {
	data, err := os.ReadFile(c.listFile())
	if err != nil {
		return catalog.Catalog{}, false
	}
	list, err := catalog.Open(data, c.Keys)
	return list, err == nil
}

// Catalog returns the list of builds: the server's, or the one kept from
// before while the server cannot be reached or hands out one the app does
// not take.
func (c *Client) Catalog(ctx context.Context) (catalog.Catalog, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.list != nil && time.Since(c.at) < listAge {
		return *c.list, nil
	}
	old, haveOld := c.kept()
	fresh, data, err := c.fetchList(ctx)
	switch {
	case err == nil && haveOld && fresh.Serial < old.Serial:
		// A list from before the one the app has seen: someone hands out
		// an old one, to offer an old build.
		c.say("server: its list of builds is older (serial %d) than the one kept (serial %d): going by the one kept", fresh.Serial, old.Serial)
		fresh = old
	case err == nil:
		if !haveOld || fresh.Serial != old.Serial {
			c.say("server: list of builds, serial %d, %d builds", fresh.Serial, len(fresh.Cores))
		}
		if err := keep(c.listFile(), data); err != nil {
			c.say("server: could not keep the list of builds: %v", err)
		}
	case ctx.Err() != nil:
		return catalog.Catalog{}, ctx.Err()
	case haveOld:
		c.say("server: %v: going by the list of builds kept from before (serial %d)", err, old.Serial)
		// The server is asked again the next time: this one is not kept
		// as the answer of the moment.
		return old, nil
	default:
		return catalog.Catalog{}, err
	}
	c.list, c.at = &fresh, time.Now()
	return fresh, nil
}

// fetchList gets the server's list and checks who signed it.
func (c *Client) fetchList(ctx context.Context) (catalog.Catalog, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	res, err := c.get(ctx, "catalog/v1/catalog.json")
	if err != nil {
		return catalog.Catalog{}, nil, fmt.Errorf("%w: %v", backend.ErrOffline, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxList+1))
	if err != nil {
		return catalog.Catalog{}, nil, fmt.Errorf("%w: %v", backend.ErrOffline, err)
	}
	if len(data) > maxList {
		return catalog.Catalog{}, nil, fmt.Errorf("%w: it is too long to be one", backend.ErrUntrusted)
	}
	list, err := catalog.Open(data, c.Keys)
	if err != nil {
		return catalog.Catalog{}, nil, fmt.Errorf("%w: %v", backend.ErrUntrusted, err)
	}
	return list, data, nil
}

// keep writes a file so that it is there whole or not at all.
func keep(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Newest returns the newest ZFlashCore for a camera model that goes with
// this app.
func (c *Client) Newest(ctx context.Context, model string) (catalog.Core, error) {
	list, err := c.Catalog(ctx)
	if err != nil {
		return catalog.Core{}, err
	}
	line := vers.Line(c.Version)
	if core, ok := list.Newest(model, line); ok {
		return core, nil
	}
	// The camera has builds, and none of this app's line: when one of
	// them is from after it, a newer app is what goes with them.
	for _, core := range list.Cores {
		if strings.EqualFold(core.Camera, model) && vers.Compare(vers.Line(core.Version), line) > 0 {
			return catalog.Core{}, backend.ErrAppOld
		}
	}
	return catalog.Core{}, backend.ErrNoBuild
}

// imageFile is where the image of a build is kept: in a folder of its own,
// under the name it gets on the memory card.
func (c *Client) imageFile(core catalog.Core) string {
	return filepath.Join(c.Dir, "cores", core.SHA256[:24], core.File)
}

// DownloadOS returns the image of the newest ZFlashCore for a camera model:
// the copy kept from before, or the server's, once it is the file the list
// describes.
func (c *Client) DownloadOS(ctx context.Context, model string, progress func(percent int)) (string, error) {
	core, err := c.Newest(ctx, model)
	if err != nil {
		return "", err
	}
	path := c.imageFile(core)
	if size, sum, err := digest(path); err == nil && size == core.Size && sum == core.SHA256 {
		c.say("server: zflashcore %s for %s: the copy kept from before", core.Version, core.Camera)
		if progress != nil {
			progress(100)
		}
		return path, nil
	}
	c.say("server: zflashcore %s for %s: downloading %d bytes", core.Version, core.Camera, core.Size)
	if err := c.download(ctx, core, path, progress); err != nil {
		return "", err
	}
	return path, nil
}

func (c *Client) download(ctx context.Context, core catalog.Core, path string, progress func(percent int)) error {
	ctx, cancel := context.WithTimeout(ctx, fileTimeout)
	defer cancel()
	res, err := c.get(ctx, core.Path)
	if err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %v", backend.ErrOffline, err)
	}
	defer res.Body.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".part"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}
	// What is not the image, or not all of it, is not left behind.
	done := false
	defer func() {
		file.Close()
		if !done {
			os.Remove(tmp)
		}
	}()

	sum := sha256.New()
	buf := make([]byte, 32<<10)
	var got int64
	last := -1
	// One byte more than the image has is read, to see that there is none.
	body := io.LimitReader(res.Body, core.Size+1)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := file.Write(buf[:n]); werr != nil {
				return werr
			}
			sum.Write(buf[:n])
			got += int64(n)
			if percent := int(min(got, core.Size) * 100 / core.Size); percent != last && progress != nil {
				last = percent
				progress(percent)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return ctx.Err()
			}
			return fmt.Errorf("%w: %v", backend.ErrOffline, err)
		}
	}
	if got != core.Size || hex.EncodeToString(sum.Sum(nil)) != core.SHA256 {
		return fmt.Errorf("%w: %d bytes with sha256 %s, where the list says %d and %s", backend.ErrDamaged, got, hex.EncodeToString(sum.Sum(nil)), core.Size, core.SHA256)
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	done = true
	return nil
}

// digest returns the size of a file and its SHA-256.
func digest(path string) (int64, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer file.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, io.LimitReader(file, catalog.MaxImage+1))
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(sum.Sum(nil)), nil
}

// The app's update files are named after the system they are for, and the
// page that hands out its installer after the system too.
func target() (manifest, page string) {
	if runtime.GOOS == "darwin" {
		return "update-darwin-universal.json", "mac"
	}
	return "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json", "win-x64"
}

// LatestRelease returns the newest version of the app, as the server's
// update files say it, and where its installer is.
func (c *Client) LatestRelease(ctx context.Context) (backend.Release, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	manifest, page := target()
	res, err := c.get(ctx, "zflashkit/"+manifest)
	if err != nil {
		return backend.Release{}, err
	}
	defer res.Body.Close()
	var m struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxList)).Decode(&m); err != nil || vers.Line(m.Version) == "" {
		return backend.Release{}, errors.New("the server's update file does not say a version")
	}
	return backend.Release{Version: m.Version, URL: strings.TrimSuffix(c.Base, "/") + "/zflashkit/latest/" + page}, nil
}

var _ backend.Server = (*Client)(nil)

// Updates is where the app's own update files come from when the app is
// pointed at another server than its own: the framework's updater asks it
// in place of the address the app was built with (mygo.Updater.SetSource).
// What it hands over is checked as ever: an update has to be signed with
// the key the app was built with, wherever it comes from.
type Updates struct {
	Client *Client
}

// Manifest returns the update file of this platform: the one for both
// architectures of a Mac where there is one, as a release has, and else the
// one of this architecture.
func (u Updates) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	manifest, _ := target()
	res, err := u.Client.get(ctx, "zflashkit/"+manifest)
	if err != nil && runtime.GOOS == "darwin" {
		res, err = u.Client.get(ctx, "zflashkit/update-darwin-"+runtime.GOARCH+".json")
	}
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

// Open returns a file the update file names. It names them at the app's own
// address: the same file is asked of this server.
func (u Updates) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	name, ok := strings.CutPrefix(url, Address+"/zflashkit/")
	if !ok || name == "" || strings.ContainsAny(name, "/?#") {
		return nil, fmt.Errorf("%s is not a file of the app's updates", url)
	}
	res, err := u.Client.get(ctx, "zflashkit/"+name)
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

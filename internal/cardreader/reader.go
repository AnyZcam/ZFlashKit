// Package cardreader is the memory card in a card reader of this
// computer: the real backend.CardReader.
//
// The work is done by the module cardtool, which is kept in a repository
// of its own, beside this one, and has a command to try it with. This
// package only puts what cardtool says into the app's own words.
package cardreader

import (
	"context"
	"errors"
	"fmt"

	"cardtool/cardreader"

	"zflashkit/internal/backend"
)

// Reader is the memory card in a card reader of this computer.
type Reader struct {
	r *cardreader.Reader
}

// New returns the reader of this system. dir is a directory of the app's
// own, where the reader keeps a copy of the sectors it replaces. log,
// which may be nil, is told what the reader does.
func New(dir string, log func(message string)) *Reader {
	return &Reader{r: cardreader.New(dir, log)}
}

// Supported reports whether this system has a card reader part.
func Supported() bool { return cardreader.Supported() }

// RunHelper does what the app was started for when the reader started it
// again, as an administrator, to add an MBR to a card on Windows, and
// reports true with the exit code; it reports false for the app started
// as itself.
func RunHelper(args []string) (code int, ran bool) { return cardreader.RunHelper(args) }

// Describe names the card in the reader, with its size, or returns "".
func (r *Reader) Describe() string { return r.r.Describe() }

// kind is a card's kind in the app's words.
func kind(k cardreader.Kind) backend.CardKind {
	switch k {
	case cardreader.KindSD:
		return backend.CardSD
	case cardreader.KindCFexpressB:
		return backend.CardCFexpressB
	}
	return backend.CardUnknown
}

// failure is an error of the reader as the app knows them: a card to
// format is a *backend.FormatError, and a user who declined is
// backend.ErrCanceled.
func failure(err error) error {
	var format *cardreader.FormatError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &format):
		return &backend.FormatError{Found: format.Found, Err: err}
	case errors.Is(err, cardreader.ErrCanceled):
		return fmt.Errorf("%w (%w)", backend.ErrCanceled, err)
	}
	return err
}

// Watch follows the card reader until ctx is done.
func (r *Reader) Watch(ctx context.Context, fn func(present bool, kind backend.CardKind)) {
	r.r.Watch(ctx, func(present bool, k cardreader.Kind) { fn(present, kind(k)) })
}

// PartitionTable reads which partition table the card has.
func (r *Reader) PartitionTable(ctx context.Context) (backend.PartitionTable, error) {
	table, err := r.r.PartitionTable(ctx)
	if err != nil {
		return "", failure(err)
	}
	if table == cardreader.TableMBR {
		return backend.TableMBR, nil
	}
	return backend.TableGPT, nil
}

// AddMBR turns a card that has a GPT only into one with an MBR.
func (r *Reader) AddMBR(ctx context.Context) error { return failure(r.r.AddMBR(ctx)) }

// CopyOS copies the ZFlashCore image at path to the card's file system, as
// the one file a camera starts from: under its own name when a camera
// starts from a file of that name, and as SAPPLED.BIN otherwise. Other such
// files on the card are moved aside, and none is deleted.
func (r *Reader) CopyOS(ctx context.Context, path string, progress func(percent int)) error {
	_, _, err := r.r.CopyBoot(ctx, path, progress)
	return failure(err)
}

// Unmount makes the card safe to remove.
func (r *Reader) Unmount(ctx context.Context) error { return failure(r.r.Unmount(ctx)) }

var _ backend.CardReader = (*Reader)(nil)

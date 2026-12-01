package cardreader

import (
	"errors"
	"testing"

	"cardtool/cardreader"
	"cardtool/partition"

	"zflashkit/internal/backend"
)

// What cardtool says reaches the app in the app's own words.
func TestWords(t *testing.T) {
	for k, want := range map[cardreader.Kind]backend.CardKind{
		cardreader.KindSD: backend.CardSD, cardreader.KindCFexpressB: backend.CardCFexpressB, cardreader.KindUnknown: backend.CardUnknown,
	} {
		if kind(k) != want {
			t.Errorf("kind(%q) = %q, want %q", k, kind(k), want)
		}
	}

	var format *backend.FormatError
	err := failure(&cardreader.FormatError{Found: "NTFS", Err: &partition.NoDataPartitionError{Found: []partition.FS{partition.FSNTFS}}})
	if !errors.As(err, &format) || format.Found != "NTFS" || !errors.Is(err, partition.ErrNoDataPartition) {
		t.Errorf("a card to format: %v", err)
	}
	if err := failure(cardreader.ErrCanceled); !errors.Is(err, backend.ErrCanceled) || errors.As(err, &format) {
		t.Errorf("a user who declined: %v", err)
	}
	other := errors.New("the card is in use by another program")
	if failure(other) != other || failure(nil) != nil {
		t.Error("any other error is not as it was")
	}
}

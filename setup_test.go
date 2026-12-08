package main

import (
	"testing"
	"time"

	"zflashkit/internal/backend"
	"zflashkit/internal/backend/sim"
)

// waitCard waits until the memory card step is as ok says.
func waitCard(t *testing.T, s *Setup, what string, ok func(CardState) bool) CardState {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if state := s.State(); ok(state) {
			return state
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s: the card step is %+v", what, s.State())
	return CardState{}
}

// A card that the reader shows as a fixed disk is offered to the user, and
// is taken for the card only once they choose it.
func TestChooseCard(t *testing.T) {
	world := sim.New("0.2.0")
	s := newSetup(world.CardReader(), world.Server(), &Log{}, nil)
	s.SelectModel("ZR")
	world.SetFixed(true)
	world.SetTable(backend.TableMBR)
	s.Scan()
	defer s.Cancel()
	if state := s.State(); len(state.Unsure) != 0 || state.Present {
		t.Fatalf("without a card: %+v", state)
	}

	world.SetCardIn(true)
	state := waitCard(t, s, "a fixed disk", func(c CardState) bool { return len(c.Unsure) == 1 })
	if state.Present || state.Card != CardWait {
		t.Fatalf("a fixed disk is taken for the card unasked: %+v", state)
	}
	if err := s.ChooseCard("disk1"); err == nil {
		t.Error("a disk that is not offered was chosen")
	}
	if err := s.ChooseCard(state.Unsure[0].ID); err != nil {
		t.Fatal(err)
	}
	state = waitCard(t, s, "the chosen card", func(c CardState) bool { return c.Present && c.Card == CardMBR })
	if len(state.Unsure) != 0 {
		t.Errorf("the chosen card is still offered: %+v", state.Unsure)
	}

	// Taken out and put back, it is offered again.
	world.SetCardIn(false)
	waitCard(t, s, "the card taken out", func(c CardState) bool { return !c.Present && len(c.Unsure) == 0 })
	world.SetCardIn(true)
	state = waitCard(t, s, "the card put back", func(c CardState) bool { return len(c.Unsure) == 1 })
	if state.Present {
		t.Error("a card chosen before it was taken out is taken again unasked")
	}
}

// A card the camera cannot start from says why, and gets nothing copied
// to it.
func TestUnfitCard(t *testing.T) {
	world := sim.New("0.2.0")
	s := newSetup(world.CardReader(), world.Server(), &Log{}, nil)
	s.SelectModel("ZR")
	world.SetTooLarge(true)
	world.SetTable(backend.TableMBR)
	s.Scan()
	defer s.Cancel()
	world.SetCardIn(true)
	state := waitCard(t, s, "a card larger than 2 TB", func(c CardState) bool { return c.Card == CardUnfit })
	if state.Unfit != "large" || state.Copy != CopyIdle {
		t.Fatalf("%+v", state)
	}
	// Another card: the step starts over, and says nothing of the first.
	world.SetTooLarge(false)
	state = waitCard(t, s, "a card of 2 TB or less", func(c CardState) bool { return c.Card == CardMBR })
	if state.Unfit != "" {
		t.Errorf("the first card's trouble is still said: %+v", state)
	}
}

// A card that says it is a CFexpress 4.0 one is warned of, and the steps go
// on with it; the next card is not.
func TestCFexpress4Card(t *testing.T) {
	world := sim.New("0.2.0")
	s := newSetup(world.CardReader(), world.Server(), &Log{}, nil)
	s.SelectModel("Z6III")
	world.SetCFexpress4(true)
	world.SetTable(backend.TableMBR)
	s.Scan()
	defer s.Cancel()
	world.SetCardIn(true)
	state := waitCard(t, s, "a CFexpress 4.0 card", func(c CardState) bool { return c.Card == CardMBR })
	if !state.CFexpress4 {
		t.Fatalf("the card is not warned of: %+v", state)
	}
	world.SetCardIn(false)
	waitCard(t, s, "the card taken out", func(c CardState) bool { return !c.Present })
	world.SetCFexpress4(false)
	world.SetCardIn(true)
	state = waitCard(t, s, "a CFexpress 2.0 card", func(c CardState) bool { return c.Card == CardMBR })
	if state.CFexpress4 {
		t.Errorf("the first card's warning is still said: %+v", state)
	}
}

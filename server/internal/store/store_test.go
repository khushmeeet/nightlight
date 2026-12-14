package store_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/store"
	"github.com/khushmeeet/nightlight/server/internal/store/storetest"
)

func newUser(t *testing.T, st *store.Store, handle string) store.User {
	t.Helper()
	u, err := st.CreateUser(t.Context(), store.NewUser{
		Handle: handle, DisplayName: handle, AvatarColour: "#123456",
		Email: handle + "@example.com", PasswordHash: "x",
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestTables(t *testing.T) {
	st := storetest.New(t)
	ctx := t.Context()
	ada, bob := newUser(t, st, "ada"), newUser(t, st, "bob")
	guest, bot := "Theo", "Pip"
	now := time.Now()

	row := store.TableRow{
		Slug: "rosy-wren-51", Game: "four-in-a-row", HostID: &ada.ID,
		Config: json.RawMessage(`{"players":3}`), Phase: "lobby", Version: 1,
		State: json.RawMessage(`{"v":1}`),
		Seats: []store.SeatRow{
			{Seat: 0, UserID: &ada.ID, Ready: true, JoinedAt: now},
			{Seat: 1, GuestName: &guest, JoinedAt: now},
			{Seat: 2, GuestName: &bot, IsBot: true, JoinedAt: now},
		},
	}
	if err := st.SaveTable(ctx, row); err != nil {
		t.Fatal(err)
	}
	// Saving again replaces the seats rather than adding to them.
	row.Seats[1] = store.SeatRow{Seat: 1, UserID: &bob.ID, JoinedAt: now}
	if err := st.SaveTable(ctx, row); err != nil {
		t.Fatal(err)
	}
	for _, u := range []store.User{ada, bob} {
		slugs, err := st.UserTables(ctx, u.ID)
		if err != nil || !slices.Equal(slugs, []string{"rosy-wren-51"}) {
			t.Fatalf("UserTables(%s) = %v, %v", u.Handle, slugs, err)
		}
	}

	if err := st.SaveTableState(ctx, "rosy-wren-51", "playing", 2, json.RawMessage(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	state, err := st.TableState(ctx, "rosy-wren-51")
	if err != nil || string(state) != `{"v": 2}` {
		t.Fatalf("TableState = %s, %v", state, err)
	}
	if err := st.SaveTableState(ctx, "nope", "playing", 2, state); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SaveTableState of a missing table: %v", err)
	}

	if ok, _ := st.TableExists(ctx, "rosy-wren-51"); !ok {
		t.Fatal("table should exist")
	}
	if err := st.DeleteTable(ctx, "rosy-wren-51"); err != nil {
		t.Fatal(err)
	}
	if slugs, _ := st.UserTables(ctx, ada.ID); len(slugs) != 0 {
		t.Fatalf("seats should go with their table: %v", slugs)
	}
	if _, err := st.TableState(ctx, "rosy-wren-51"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("TableState of a deleted table: %v", err)
	}
}

func TestPlayCounts(t *testing.T) {
	st := storetest.New(t)
	ctx := t.Context()
	ada, bob := newUser(t, st, "ada"), newUser(t, st, "bob")
	for range 2 {
		if err := st.AddPlays(ctx, "chess", []int64{ada.ID, bob.ID}); err != nil {
			t.Fatal(err)
		}
	}
	st.AddPlays(ctx, "hearts", []int64{ada.ID})
	counts, err := st.PlayCounts(ctx, ada.ID)
	if err != nil || counts["chess"] != 2 || counts["hearts"] != 1 {
		t.Fatalf("PlayCounts = %v, %v", counts, err)
	}
}

func TestFriendRequests(t *testing.T) {
	st := storetest.New(t)
	ctx := t.Context()
	ada, bob, cat := newUser(t, st, "ada"), newUser(t, st, "bob"), newUser(t, st, "cat")
	status := func(from, to store.User) string {
		t.Helper()
		s, err := st.RequestStatus(ctx, from.ID, to.ID)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	req, accepted, err := st.SendFriendRequest(ctx, ada.ID, bob.ID)
	if err != nil || accepted || status(ada, bob) != store.RequestPending {
		t.Fatalf("send: %v %v %q", accepted, err, status(ada, bob))
	}
	if _, _, err := st.SendFriendRequest(ctx, ada.ID, bob.ID); !errors.Is(err, store.ErrRequestPending) {
		t.Fatalf("send twice: %v", err)
	}

	// Only the receiver can decline, once; the sender no longer sees it.
	if _, err := st.DeclineFriendRequest(ctx, ada.ID, req.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("sender declines: %v", err)
	}
	if from, err := st.DeclineFriendRequest(ctx, bob.ID, req.ID); err != nil || from != ada.ID {
		t.Fatalf("decline: %d %v", from, err)
	}
	if status(ada, bob) != store.RequestDeclined {
		t.Fatalf("declined request is %q", status(ada, bob))
	}
	if _, err := st.DeclineFriendRequest(ctx, bob.ID, req.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("decline twice: %v", err)
	}
	if _, sent, _ := st.FriendRequests(ctx, ada.ID); len(sent) != 0 {
		t.Fatalf("declined requests leave the sender's list: %+v", sent)
	}

	// Asking again reopens the request; accepting it makes friends.
	again, _, err := st.SendFriendRequest(ctx, ada.ID, bob.ID)
	if err != nil || again.ID != req.ID || status(ada, bob) != store.RequestPending {
		t.Fatalf("ask again: %+v %v %q", again, err, status(ada, bob))
	}
	if _, err := st.AcceptFriendRequest(ctx, bob.ID, req.ID); err != nil || status(ada, bob) != store.RequestAccepted {
		t.Fatalf("accept: %v %q", err, status(ada, bob))
	}
	if ok, _ := st.AreFriends(ctx, ada.ID, bob.ID); !ok {
		t.Fatal("accepting makes friends")
	}
	if _, err := st.CancelFriendRequest(ctx, ada.ID, req.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cancel an answered request: %v", err)
	}

	// After unfriending, crossing requests accept each other.
	if err := st.RemoveFriend(ctx, ada.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	st.SendFriendRequest(ctx, bob.ID, ada.ID)
	if _, accepted, err := st.SendFriendRequest(ctx, ada.ID, bob.ID); err != nil || !accepted || status(bob, ada) != store.RequestAccepted {
		t.Fatalf("crossed requests: %v %v %q", accepted, err, status(bob, ada))
	}

	// Cancelling takes a pending request back altogether.
	toAda, _, _ := st.SendFriendRequest(ctx, cat.ID, ada.ID)
	if _, err := st.CancelFriendRequest(ctx, ada.ID, toAda.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("only the sender cancels: %v", err)
	}
	if to, err := st.CancelFriendRequest(ctx, cat.ID, toAda.ID); err != nil || to != ada.ID || status(cat, ada) != "" {
		t.Fatalf("cancel: %d %v %q", to, err, status(cat, ada))
	}
}

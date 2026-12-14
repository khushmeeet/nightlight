package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// events opens the member's event stream and returns the event types as
// they arrive.
func (c *client) events() <-chan string {
	t := c.h.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", c.h.srv.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	// Headers arrive with the first flush, which comes after the stream is
	// subscribed: once Do returns, no event can be missed.
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("event stream: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	out := make(chan string, 64)
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var ev struct{ Type string }
				json.Unmarshal([]byte(data), &ev)
				out <- ev.Type
			}
		}
	}()
	return out
}

// waitEvent waits for an event of type typ, skipping others.
func waitEvent(t *testing.T, events <-chan string, typ string) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case got := <-events:
			if got == typ {
				return
			}
		case <-timeout:
			t.Fatalf("no %q event", typ)
		}
	}
}

// befriend makes a and b friends; b is found by handle.
func befriend(a, b *client, bHandle string) {
	a.h.t.Helper()
	var p profile
	a.must(http.StatusCreated, "POST", "/api/friend-requests", map[string]string{"handle": bHandle}, &p)
	var reqs struct{ Received []friendRequest }
	b.must(http.StatusOK, "GET", "/api/friend-requests", nil, &reqs)
	b.must(http.StatusOK, "POST", "/api/friend-requests/"+itoa(reqs.Received[0].ID)+"/accept", nil, nil)
}

func TestFriendRequests(t *testing.T) {
	h := newHarness(t)
	ada, adaAcct := h.signup("ada")
	bob, bobAcct := h.signup("bob")
	cat, _ := h.signup("cat")
	dan, _ := h.signup("dan")
	bobEvents := bob.events()

	var p profile
	ada.must(http.StatusCreated, "POST", "/api/friend-requests", map[string]string{"handle": "Bob"}, &p)
	if p.ID != bobAcct.ID || p.Relation != "sent" {
		t.Fatalf("request sent: %+v", p)
	}
	waitEvent(t, bobEvents, "friend-requests")

	for _, c := range []struct {
		body       map[string]string
		status     int
		code, desc string
	}{
		{map[string]string{"handle": "bob"}, http.StatusConflict, "request_pending", "twice"},
		{map[string]string{"handle": "ada"}, http.StatusBadRequest, "invalid", "to yourself"},
		{map[string]string{"handle": "nobody"}, http.StatusNotFound, "user_not_found", "to nobody"},
		{map[string]string{}, http.StatusBadRequest, "invalid", "to no one"},
	} {
		res := ada.do("POST", "/api/friend-requests", c.body)
		if code, _ := res.errorOf(t); res.status != c.status || code != c.code {
			t.Errorf("request %s: %d %s", c.desc, res.status, res.body)
		}
	}

	var me meResponse
	bob.must(http.StatusOK, "GET", "/api/me", nil, &me)
	if me.Badges.FriendRequests != 1 {
		t.Fatalf("badges %+v", me.Badges)
	}
	var reqs struct{ Received, Sent []friendRequest }
	bob.must(http.StatusOK, "GET", "/api/friend-requests", nil, &reqs)
	if len(reqs.Received) != 1 || reqs.Received[0].User.Handle != "ada" || len(reqs.Sent) != 0 {
		t.Fatalf("bob's requests: %+v", reqs)
	}
	ada.must(http.StatusOK, "GET", "/api/friend-requests", nil, &reqs)
	if len(reqs.Sent) != 1 || reqs.Sent[0].User.Relation != "sent" {
		t.Fatalf("ada's requests: %+v", reqs)
	}
	ada.must(http.StatusNotFound, "POST", "/api/friend-requests/"+itoa(reqs.Sent[0].ID)+"/accept", nil, nil)

	bob.must(http.StatusOK, "POST", "/api/friend-requests/"+itoa(reqs.Sent[0].ID)+"/accept", nil, &p)
	if p.Handle != "ada" || p.Relation != "friend" {
		t.Fatalf("accepted: %+v", p)
	}
	var friends []friend
	ada.must(http.StatusOK, "GET", "/api/friends", nil, &friends)
	if len(friends) != 1 || friends[0].Handle != "bob" || !friends[0].Online {
		t.Fatalf("ada's friends (bob has the app open): %+v", friends)
	}
	bob.must(http.StatusOK, "GET", "/api/friends", nil, &friends)
	if len(friends) != 1 || friends[0].ID != adaAcct.ID || friends[0].Online {
		t.Fatalf("bob's friends: %+v", friends)
	}
	res := ada.do("POST", "/api/friend-requests", map[string]string{"handle": "bob"})
	if code, _ := res.errorOf(t); code != "already_friends" {
		t.Fatalf("request to a friend: %s", res.body)
	}

	// Asking someone who has already asked you makes you friends.
	cat.must(http.StatusCreated, "POST", "/api/friend-requests", map[string]string{"email": "ADA@example.com"}, nil)
	ada.must(http.StatusOK, "POST", "/api/friend-requests", map[string]string{"handle": "cat"}, &p)
	if p.Relation != "friend" {
		t.Fatalf("crossed requests: %+v", p)
	}
	cat.must(http.StatusOK, "GET", "/api/friend-requests", nil, &reqs)
	if len(reqs.Sent)+len(reqs.Received) != 0 {
		t.Fatalf("crossed requests are used up: %+v", reqs)
	}

	// Declining a received request, and cancelling a sent one.
	dan.must(http.StatusCreated, "POST", "/api/friend-requests", map[string]string{"handle": "ada"}, nil)
	ada.must(http.StatusOK, "GET", "/api/friend-requests", nil, &reqs)
	ada.must(http.StatusNotFound, "DELETE", "/api/friend-requests/"+itoa(reqs.Received[0].ID), nil, nil)
	ada.must(http.StatusNoContent, "POST", "/api/friend-requests/"+itoa(reqs.Received[0].ID)+"/decline", nil, nil)
	ada.must(http.StatusNotFound, "POST", "/api/friend-requests/"+itoa(reqs.Received[0].ID)+"/decline", nil, nil)
	dan.must(http.StatusOK, "GET", "/api/friend-requests", nil, &reqs)
	if len(reqs.Sent) != 0 {
		t.Fatalf("a declined request leaves the sender's list quietly: %+v", reqs)
	}
	dan.must(http.StatusCreated, "POST", "/api/friend-requests", map[string]string{"handle": "ada"}, nil)
	dan.must(http.StatusOK, "GET", "/api/friend-requests", nil, &reqs)
	dan.must(http.StatusNoContent, "DELETE", "/api/friend-requests/"+itoa(reqs.Sent[0].ID), nil, nil)
	ada.must(http.StatusOK, "GET", "/api/friend-requests", nil, &reqs)
	if len(reqs.Received) != 0 {
		t.Fatalf("answered requests are gone: %+v", reqs)
	}
}

func TestGroups(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	bob, bobAcct := h.signup("bob")
	cat, catAcct := h.signup("cat")
	_, danAcct := h.signup("dan")
	befriend(ada, bob, "bob")
	befriend(ada, cat, "cat")
	bobEvents := bob.events()

	var g group
	ada.must(http.StatusCreated, "POST", "/api/groups", map[string]any{
		"name": "  Tuesday   club ", "memberIds": []int64{bobAcct.ID},
	}, &g)
	if g.Name != "Tuesday club" || g.Colour == "" || !slices.Equal(g.MemberIDs, []int64{bobAcct.ID}) {
		t.Fatalf("created %+v", g)
	}
	path := "/api/groups/" + itoa(g.ID)
	ada.must(http.StatusOK, "POST", path+"/members", map[string]any{"userIds": []int64{catAcct.ID, bobAcct.ID}}, &g)
	if !slices.Equal(g.MemberIDs, []int64{bobAcct.ID, catAcct.ID}) {
		t.Fatalf("members %v", g.MemberIDs)
	}
	res := ada.do("POST", path+"/members", map[string]any{"userIds": []int64{danAcct.ID}})
	if _, field := res.errorOf(t); res.status != http.StatusBadRequest || field != "userIds" {
		t.Fatalf("adding a stranger: %s", res.body)
	}
	res = ada.do("POST", "/api/groups", map[string]any{"name": " "})
	if _, field := res.errorOf(t); field != "name" {
		t.Fatalf("unnamed group: %s", res.body)
	}
	ada.must(http.StatusOK, "PATCH", path, map[string]any{"colour": "#AABBCC"}, &g)
	if g.Colour != "#aabbcc" || g.Name != "Tuesday club" {
		t.Fatalf("recoloured %+v", g)
	}

	// Groups are private to their owner.
	var groups []group
	bob.must(http.StatusOK, "GET", "/api/groups", nil, &groups)
	if len(groups) != 0 {
		t.Fatalf("bob sees %+v", groups)
	}
	bob.must(http.StatusNotFound, "PATCH", path, map[string]any{"name": "Mine"}, nil)
	bob.must(http.StatusNotFound, "DELETE", path, nil, nil)

	// Removing a friend takes them out of your groups.
	ada.must(http.StatusNoContent, "DELETE", "/api/friends/"+itoa(bobAcct.ID), nil, nil)
	waitEvent(t, bobEvents, "friends")
	ada.must(http.StatusOK, "GET", "/api/groups", nil, &groups)
	if len(groups) != 1 || !slices.Equal(groups[0].MemberIDs, []int64{catAcct.ID}) {
		t.Fatalf("after unfriending bob: %+v", groups)
	}
	ada.must(http.StatusNotFound, "DELETE", "/api/friends/"+itoa(bobAcct.ID), nil, nil)

	ada.must(http.StatusNoContent, "DELETE", path+"/members/"+itoa(catAcct.ID), nil, nil)
	ada.must(http.StatusNotFound, "DELETE", path+"/members/"+itoa(catAcct.ID), nil, nil)
	ada.must(http.StatusNoContent, "DELETE", path, nil, nil)
	ada.must(http.StatusOK, "GET", "/api/groups", nil, &groups)
	var friends []friend
	ada.must(http.StatusOK, "GET", "/api/friends", nil, &friends)
	if len(groups) != 0 || len(friends) != 1 || friends[0].Handle != "cat" {
		t.Fatalf("deleting a group keeps friends: %+v %+v", groups, friends)
	}
}

func TestInvites(t *testing.T) {
	h := newHarness(t)
	ada, adaAcct := h.signup("ada")
	bob, bobAcct := h.signup("bob")
	cat, catAcct := h.signup("cat")
	_, danAcct := h.signup("dan")
	befriend(ada, bob, "bob")
	befriend(ada, cat, "cat")
	bobEvents := bob.events()

	var g group
	ada.must(http.StatusCreated, "POST", "/api/groups", map[string]any{
		"name": "Board games", "memberIds": []int64{bobAcct.ID, catAcct.ID},
	}, &g)
	var tbl tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &tbl)
	invitesPath := "/api/tables/" + tbl.Slug + "/invites"

	var sent []invite
	ada.must(http.StatusOK, "POST", invitesPath, map[string]any{
		"groupIds": []int64{g.ID}, "userIds": []int64{bobAcct.ID},
	}, &sent)
	if len(sent) != 2 || sent[0].Status != "pending" || sent[0].From.ID != adaAcct.ID {
		t.Fatalf("invites %+v", sent)
	}
	waitEvent(t, bobEvents, "invites")

	res := ada.do("POST", invitesPath, map[string]any{"userIds": []int64{danAcct.ID}})
	if _, field := res.errorOf(t); field != "userIds" {
		t.Fatalf("inviting a stranger: %s", res.body)
	}
	res = bob.do("POST", invitesPath, map[string]any{"userIds": []int64{catAcct.ID}})
	if code, _ := res.errorOf(t); code != "not_seated" {
		t.Fatalf("inviting to someone else's table: %s", res.body)
	}

	var me meResponse
	bob.must(http.StatusOK, "GET", "/api/me", nil, &me)
	var mine []invite
	bob.must(http.StatusOK, "GET", "/api/invites", nil, &mine)
	if me.Badges.Invites != 1 || len(mine) != 1 || mine[0].Table != tbl.Slug || mine[0].GameName != "Four in a Row" {
		t.Fatalf("bob's invites: %d %+v", me.Badges.Invites, mine)
	}

	// Bob takes the last seat; cat is too late.
	var joined tableResponse
	bob.must(http.StatusOK, "POST", "/api/invites/"+itoa(mine[0].ID)+"/accept", nil, &joined)
	if joined.Seat != 1 || joined.Table.OpenSeats != 0 {
		t.Fatalf("accepted: %+v", joined)
	}
	cat.must(http.StatusOK, "GET", "/api/invites", nil, &mine)
	catInvite := "/api/invites/" + itoa(mine[0].ID)
	res = cat.do("POST", catInvite+"/accept", nil)
	if code, _ := res.errorOf(t); code != "full" {
		t.Fatalf("accepting at a full table: %s", res.body)
	}
	cat.must(http.StatusNoContent, "POST", catInvite+"/decline", nil, nil)
	cat.must(http.StatusConflict, "POST", catInvite+"/decline", nil, nil)
	ada.must(http.StatusOK, "GET", invitesPath, nil, &sent)
	if sent[0].Status != "accepted" || sent[1].Status != "declined" {
		t.Fatalf("answered invites: %+v", sent)
	}

	// Friends at a table together see so in their friend lists.
	bobLive := h.dial(tbl.Slug, bob.token)
	bobLive.until("welcome")
	adaLive := h.dial(tbl.Slug, ada.token)
	adaLive.until("welcome")
	var friends []friend
	ada.must(http.StatusOK, "GET", "/api/friends", nil, &friends)
	bobEntry := friends[slices.IndexFunc(friends, func(f friend) bool { return f.ID == bobAcct.ID })]
	if bobEntry.Playing == nil || bobEntry.Playing.Table != tbl.Slug || bobEntry.Playing.GameName != "Four in a Row" {
		t.Fatalf("bob's status: %+v", bobEntry)
	}
	if friends[0].ID != bobAcct.ID {
		t.Fatalf("online friends come first: %+v", friends)
	}

	// A declined invite can be sent again, and withdrawn.
	ada.must(http.StatusOK, "POST", invitesPath, map[string]any{"userIds": []int64{catAcct.ID, bobAcct.ID}}, &sent)
	if sent[1].Status != "pending" {
		t.Fatalf("renewed: %+v", sent)
	}
	cat.must(http.StatusNotFound, "DELETE", catInvite, nil, nil)
	ada.must(http.StatusNoContent, "DELETE", catInvite, nil, nil)
	cat.must(http.StatusOK, "GET", "/api/invites", nil, &mine)
	if len(mine) != 0 {
		t.Fatalf("withdrawn: %+v", mine)
	}

	// Joining by link answers an invite too.
	var tbl2 tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &tbl2)
	ada.must(http.StatusOK, "POST", "/api/tables/"+tbl2.Slug+"/invites", map[string]any{"userIds": []int64{catAcct.ID}}, nil)
	cat.must(http.StatusOK, "POST", "/api/tables/"+tbl2.Slug+"/join", map[string]any{}, nil)
	ada.must(http.StatusOK, "GET", "/api/tables/"+tbl2.Slug+"/invites", nil, &sent)
	if sent[0].Status != "accepted" {
		t.Fatalf("joined by link: %+v", sent)
	}

	// Invites go with their table.
	var tbl3 tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &tbl3)
	ada.must(http.StatusOK, "POST", "/api/tables/"+tbl3.Slug+"/invites", map[string]any{"userIds": []int64{catAcct.ID}}, nil)
	ada.must(http.StatusNoContent, "DELETE", "/api/tables/"+tbl3.Slug, nil, nil)
	cat.must(http.StatusOK, "GET", "/api/invites", nil, &mine)
	if len(mine) != 0 {
		t.Fatalf("cancelled table's invite: %+v", mine)
	}
}

func TestFriendsListOrder(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	for _, handle := range []string{"bob", "cat", "dan"} {
		c, _ := h.signup(handle)
		befriend(ada, c, handle)
		if handle == "cat" {
			c.events() // cat is online
		}
	}
	var friends []friend
	ada.must(http.StatusOK, "GET", "/api/friends", nil, &friends)
	var order []string
	for _, f := range friends {
		order = append(order, f.Handle)
	}
	if want := []string{"cat", "bob", "dan"}; !slices.Equal(order, want) {
		t.Fatalf("online first, then by name: got %v, want %v", order, want)
	}
}

func TestGroupLimit(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	for i := range maxGroups {
		ada.must(http.StatusCreated, "POST", "/api/groups", map[string]any{"name": "Group " + itoa(int64(i))}, nil)
	}
	res := ada.do("POST", "/api/groups", map[string]any{"name": "One too many"})
	if _, field := res.errorOf(t); res.status != http.StatusBadRequest || field != "name" {
		t.Fatalf("group %d: %d %s", maxGroups+1, res.status, res.body)
	}
}

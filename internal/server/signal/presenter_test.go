package signal

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/TNTcraftHIM/Piik/internal/server/protocol"
	"github.com/TNTcraftHIM/Piik/internal/server/room"
)

func TestPresenterHandoffPreservesMembership(t *testing.T) {
	h := startHarness(t, harnessOptions{delegatedSharing: true, siteAccessPassword: "protected"})
	host := openClientWithCookie(t, h, siteAccessCookie)
	owner := authenticate(t, host, h.room, protocol.RoleHost, "social-owner", 0, "", presenceOptions{roomOnly: true, roomSession: true, viewerPresence: true, displayName: "Owner"})
	state := func(c *testClient) protocol.PresenterStateMessage {
		t.Helper()
		var m protocol.PresenterStateMessage
		if err := json.Unmarshal(c.next("presenter-state").raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	initial := state(host)
	member := openClient(t, h)
	guest := authenticate(t, member, h.room, protocol.RoleViewer, "social-guest", 0, "", presenceOptions{displayName: "Guest"})
	view := state(member)
	if initial.Role != "host" || view.Role != "viewer" || initial.RoomID != view.RoomID || initial.Ticket == view.Ticket {
		t.Fatal("initial media roles")
	}
	subscribeInteractions(t, host)
	subscribeInteractions(t, member)
	assign := map[string]any{"type": "assign-presenter", "peerId": guest.PeerID}
	member.sendJSON(assign)
	member.next("error")
	old := openClientWithCookie(t, h, siteAccessCookie)
	mediaRoom := room.CreatedRoom{RoomID: initial.RoomID, HostToken: initial.Ticket}
	authenticate(t, old, mediaRoom, protocol.RoleHost, "picture-owner", 0, "picture_generation_12345", presenceOptions{})
	host.sendJSON(assign)
	next, guestState := state(host), state(member)
	if next.Role != "viewer" || guestState.Role != "host" || guestState.PeerID != guest.PeerID || next.RoomID == initial.RoomID {
		t.Fatal("handoff did not replace publication authority")
	}
	old.next("room-closed")
	// The presenter can publish using their private media ticket even when
	// their social room admission was by invite, without a site cookie.
	publisher := openClient(t, h)
	authenticate(t, publisher, room.CreatedRoom{RoomID: next.RoomID, HostToken: guestState.Ticket}, protocol.RoleHost, "new-publisher", 0, "guest_generation_123456", presenceOptions{})
	publisher.sendJSON(map[string]any{"type": "assign-presenter", "peerId": owner.PeerID})
	publisher.next("error")
	publisher.sendJSON(map[string]any{"type": "abandon-room"})
	publisher.next("error")
	if _, err := h.server.UpdateRoomAccess(h.room.RoomID, guestState.Ticket, protocol.SetCodeEntryPolicyRequest{Policy: protocol.CodeEntryOpen}); err == nil {
		t.Fatal("picture ticket managed social room")
	}
	host.sendJSON(map[string]any{"type": "start-sharing", "shareGeneration": "other_generation_12345", "routePolicy": map[string]any{"peerOnly": false, "natPrediction": false, "topologyOptimization": true}})
	host.next("error")
	host.sendJSON(map[string]any{"type": "send-room-interaction", "requestId": "handoff_chat_request", "payload": map[string]any{"kind": "chat", "text": "still here"}})
	member.next("room-interaction")
	h.closeClient(member)
	if cleared := state(host); cleared.Ticket != "" {
		t.Fatal("departed presenter retained media")
	}
	host.sendJSON(map[string]any{"type": "assign-presenter", "peerId": owner.PeerID})
	if back := state(host); back.Role != "host" || back.RoomID == next.RoomID {
		t.Fatal("owner cannot take back presentation")
	}
}

func TestStageModesShareMembershipAndClock(t *testing.T) {
	clock := newClock(10000)
	h := startHarness(t, harnessOptions{delegatedSharing: true, now: clock.now})
	host := openClient(t, h)
	authenticate(t, host, h.room, protocol.RoleHost, "stage-owner", 0, "", presenceOptions{roomOnly: true, roomSession: true, viewerPresence: true, displayName: "Owner"})
	state := func(c *testClient) protocol.PresenterStateMessage {
		t.Helper()
		var m protocol.PresenterStateMessage
		if err := json.Unmarshal(c.next("presenter-state").raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	first := state(host)
	guest := openClient(t, h)
	g := authenticate(t, guest, h.room, protocol.RoleViewer, "stage-guest", 0, "", presenceOptions{})
	state(guest)
	command := func(c *testClient, action, value string) {
		c.sendJSON(map[string]any{"type": "stage-action", "action": action, "value": value})
	}
	command(host, "mode", "multi")
	state(host)
	state(guest)
	command(guest, "publish", "")
	two := state(host)
	theirs := state(guest)
	if len(two.Sources) != 2 || two.Sources[0].Ticket != first.Ticket || theirs.Sources[1].Role != protocol.RoleHost {
		t.Fatal("source ownership")
	}
	command(guest, "main", g.PeerID)
	guest.next("error")
	command(host, "main", g.PeerID)
	main := state(host)
	state(guest)
	if main.PeerID != g.PeerID || main.Sources[0] != two.Sources[0] || main.Sources[1] != two.Sources[1] {
		t.Fatal("main switch replaced media tickets")
	}
	command(host, "mode", "single")
	single := state(host)
	state(guest)
	if len(single.Sources) != 1 || single.Sources[0] != two.Sources[1] {
		t.Fatal("single should retain main")
	}
	subscribeInteractions(t, guest)
	subscribeInteractions(t, host)
	command(host, "mode", "watch")
	if m := state(host); len(m.Sources) != 0 || m.Mode != "watch" {
		t.Fatal("retired publications")
	}
	state(guest)
	command(host, "source", "https://example.org/sample.mp4")
	w := state(host).Watch
	state(guest)
	host.sendJSON(map[string]any{"type": "stage-action", "action": "play", "generation": w.Generation, "position": 12})
	state(host)
	state(guest)
	clock.advance(3500)
	late := openClient(t, h)
	authenticate(t, late, h.room, protocol.RoleViewer, "stage-later", 0, "", presenceOptions{})
	if w := state(late).Watch; w == nil || w.Position != 15.5 || !w.Playing {
		t.Fatal("late viewer timeline")
	}
	command(host, "source", "https://example.org/second.mp4")
	next := state(host).Watch
	state(guest)
	state(late)
	host.sendJSON(map[string]any{"type": "stage-action", "action": "seek", "generation": w.Generation, "position": 56})
	host.sendJSON(map[string]any{"type": "stage-action", "action": "pause", "generation": next.Generation, "position": 3})
	if w := state(host).Watch; w.Generation != next.Generation || w.Playing || w.Position != 3 {
		t.Fatal("superseded control")
	}
	host.sendJSON(map[string]any{"type": "send-room-interaction", "requestId": "stage_request_chat_12", "payload": map[string]any{"kind": "chat", "text": "still in room"}})
	guest.next("room-interaction")
}

func TestSharedFilmCredentialFollowsActiveItem(t *testing.T) {
	h := startHarness(t, harnessOptions{delegatedSharing: true})
	host := openClient(t, h)
	authenticate(t, host, h.room, protocol.RoleHost, "film-owner", 0, "", presenceOptions{roomOnly: true, roomSession: true})
	host.next("presenter-state")
	host.sendJSON(map[string]any{"type": "stage-action", "action": "mode", "value": "watch"})
	host.next("presenter-state")
	guest := openClient(t, h)
	authenticate(t, guest, h.room, protocol.RoleViewer, "film-guest", 0, "", presenceOptions{})
	guest.next("presenter-state")
	const fixture = "test-only-account"
	read := func(c *testClient) protocol.PresenterStateMessage {
		t.Helper()
		raw := c.next("presenter-state").raw
		if strings.Contains(string(raw), fixture) {
			t.Fatal("credential exposed in room state")
		}
		var state protocol.PresenterStateMessage
		if err := json.Unmarshal(raw, &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	const film = "https://www.bilibili.com/bangumi/play/ep2214940"
	host.sendJSON(map[string]any{"type": "stage-action", "action": "enqueue", "credential": fixture, "items": []protocol.WatchItem{{Title: "Series", Folder: true, URL: "https://www.bilibili.com/bangumi/play/ss113506"}}})
	folder := read(host).Queue[0]
	read(guest)
	host.sendJSON(map[string]any{"type": "stage-action", "action": "enqueue", "value": folder.ID, "items": []protocol.WatchItem{{Title: "Episode", URL: film}}})
	hostState := read(host)
	state := read(guest)
	w := state.Watch
	if !state.Queue[1].Shared || hostState.Watch.MediaTicket == w.MediaTicket {
		t.Fatal("expected independent member grant")
	}
	if u, c, ok := h.server.CurrentWatchSource(w.MediaTicket, w.Generation); !ok || u != film || c != fixture {
		t.Fatal("guest cannot use shared playback")
	}
	guest.sendJSON(map[string]any{"type": "stage-action", "action": "clear"})
	guest.next("error")
	host.sendJSON(map[string]any{"type": "stage-action", "action": "unshare"})
	read(host)
	revoked := read(guest)
	if revoked.Queue[1].Shared {
		t.Fatal("sharing survived disconnect")
	}
	if _, _, ok := h.server.CurrentWatchSource(w.MediaTicket, w.Generation); ok {
		t.Fatal("retired media grant remained valid")
	}
	if _, c, ok := h.server.CurrentWatchSource(revoked.Watch.MediaTicket, revoked.Watch.Generation); !ok || c != "" {
		t.Fatal("unexpected credential after revocation")
	}
}

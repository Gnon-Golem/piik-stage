package signal

import (
	"encoding/json"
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

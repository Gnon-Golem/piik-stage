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

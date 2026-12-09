package signal

import (
	"github.com/TNTcraftHIM/Piik/internal/server/protocol"
	"github.com/TNTcraftHIM/Piik/internal/server/room"
	"github.com/coder/websocket"
)

// The social room owns membership and voice for its entire lifetime. Each
// appointment owns a fresh private picture room, with its own route and grants.
// All transitions run under Server.mu.
type pictureRoom struct {
	parent, presenter string
	room              room.CreatedRoom
}

func (s *Server) appointPresenter(parent, peer string) error {
	old := s.presentations[parent]
	if old != nil && old.presenter == peer {
		return nil
	}
	var next *pictureRoom
	if peer != "" {
		created, err := s.store.CreatePictureRoom()
		if err != nil {
			return err
		}
		next = &pictureRoom{parent: parent, presenter: peer, room: created}
	}
	if old != nil {
		if err := s.abandonRoom(old.room.RoomID); err != nil {
			if next != nil {
				_ = s.abandonRoom(next.room.RoomID)
			}
			return err
		}
		delete(s.pictureRooms, old.room.RoomID)
		delete(s.presentations, parent)
	}
	if next != nil {
		s.pictureRooms[next.room.RoomID] = next
		s.presentations[parent] = next
	}
	for member := range s.sessions.All() {
		if a := member.authenticated; a != nil && a.roomID == parent && s.isCurrentSession(member) {
			s.sendPresentation(member)
		}
	}
	return nil
}

func (s *Server) sendPresentation(member *session) {
	a := member.authenticated
	state := protocol.PresenterStateMessage{Type: "presenter-state"}
	member.pictureTicket = ""
	if p := s.presentations[a.roomID]; p != nil {
		state.RoomID, state.PeerID = p.room.RoomID, p.presenter
		member.pictureTicket = opaqueID()
		state.Role = protocol.RoleViewer
		if a.peerID == p.presenter {
			state.Role = protocol.RoleHost
			member.pictureTicket += opaqueID()
		}
		state.Ticket = member.pictureTicket
	}
	s.send(member, state)
}

func (s *Server) joinPicture(sess *session, req *authRequest, p *pictureRoom) bool {
	for member := range s.sessions.All() {
		a := member.authenticated
		if a == nil || a.roomID != p.parent || !member.open() || member.revoked || !s.isCurrentSession(member) || member.pictureTicket == "" {
			continue
		}
		if req.role == protocol.RoleHost {
			if a.peerID != p.presenter || req.token != member.pictureTicket {
				continue
			}
			req.token = p.room.HostToken
		} else {
			if a.peerID == p.presenter || req.viewerGrant != member.pictureTicket {
				continue
			}
			req.viewerGrant = p.room.ViewerGrant
		}
		// Derive endpoint identity from its admitted parent. Every member can
		// occupy only one slot in the picture graph, including after reconnect.
		req.clientID = a.peerID
		sess.pictureParent = member
		return true
	}
	return false
}

func (s *Server) retireMemberPicture(member *session) {
	if member.authenticated == nil || s.presentations == nil {
		return
	}
	a := member.authenticated
	member.pictureTicket = ""
	for child := range s.sessions.All() {
		if child.pictureParent == member {
			child.close(websocket.StatusCode(protocol.SignalCloseSessionReplaced), "Room membership ended")
		}
	}
	if p := s.presentations[a.roomID]; p != nil && p.presenter == a.peerID {
		_ = s.appointPresenter(a.roomID, "")
	}
}

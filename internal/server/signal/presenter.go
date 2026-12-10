package signal

import (
	"slices"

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

type roomStage struct {
	mode, main  string
	sources     []*pictureRoom
	queue       []protocol.WatchItem
	credentials map[string]string
	watch       *protocol.WatchState
	updated     int64
}

func (st *roomStage) source(peer string) *pictureRoom {
	for _, p := range st.sources {
		if p.presenter == peer {
			return p
		}
	}
	return nil
}

func (s *Server) addSource(parent, peer string, st *roomStage) error {
	if st.source(peer) != nil {
		return nil
	}
	created, err := s.store.CreatePictureRoom()
	if err != nil {
		return err
	}
	p := &pictureRoom{parent: parent, presenter: peer, room: created}
	s.pictureRooms[created.RoomID] = p
	st.sources = append(st.sources, p)
	if st.main == "" {
		st.main = peer
	}
	return nil
}

func (s *Server) removeSource(st *roomStage, p *pictureRoom) error {
	if err := s.abandonRoom(p.room.RoomID); err != nil {
		return err
	}
	delete(s.pictureRooms, p.room.RoomID)
	st.sources = slices.DeleteFunc(st.sources, func(other *pictureRoom) bool { return p == other })
	if st.main == p.presenter {
		st.main = ""
		if len(st.sources) > 0 {
			st.main = st.sources[0].presenter
		}
	}
	return nil
}

func (s *Server) keepSource(st *roomStage, peer string) error {
	for _, p := range slices.Clone(st.sources) {
		if p.presenter != peer {
			if err := s.removeSource(st, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) clearStage(parent string) {
	st := s.presentations[parent]
	delete(s.presentations, parent)
	_ = s.keepSource(st, "")
}

func (s *Server) appointPresenter(parent, peer string) error {
	st := s.presentations[parent]
	if st == nil {
		st = &roomStage{mode: "single"}
		s.presentations[parent] = st
	}
	if peer != "" {
		if err := s.addSource(parent, peer, st); err != nil {
			return err
		}
	}
	if err := s.keepSource(st, peer); err != nil {
		return err
	}
	s.broadcastStage(parent)
	return nil
}

func (s *Server) broadcastStage(parent string) {
	for member := range s.sessions.All() {
		if a := member.authenticated; a != nil && a.roomID == parent && s.isCurrentSession(member) {
			s.sendPresentation(member)
		}
	}
}

func (s *Server) sendPresentation(member *session) {
	a := member.authenticated
	msg := protocol.PresenterStateMessage{Type: "presenter-state"}
	tickets := make(map[string]string)
	if st := s.presentations[a.roomID]; st != nil {
		msg.Mode = st.mode
		msg.Queue = st.queue
		for _, p := range st.sources {
			id := p.room.RoomID
			entry := protocol.StageSource{RoomID: id, PeerID: p.presenter, Role: protocol.RoleViewer, Ticket: member.pictureTickets[id]}
			if a.peerID == p.presenter {
				entry.Role = protocol.RoleHost
			}
			if entry.Ticket == "" {
				entry.Ticket = opaqueID()
				if entry.Role == protocol.RoleHost {
					entry.Ticket += opaqueID()
				}
			}
			tickets[id] = entry.Ticket
			msg.Sources = append(msg.Sources, entry)
			if p.presenter == st.main {
				msg.PeerID, msg.RoomID, msg.Role, msg.Ticket = entry.PeerID, id, entry.Role, entry.Ticket
			}
		}
		if st.watch != nil {
			watch := *st.watch
			if watch.Playing {
				watch.Position += float64(max(0, s.now()-st.updated)) / 1000 * st.watch.Rate
			}
			if member.mediaTicket == "" {
				member.mediaTicket = opaqueID()
			}
			watch.MediaTicket = member.mediaTicket
			msg.Watch = &watch
		}
	}
	member.pictureTickets = tickets
	s.send(member, msg)
}

func (s *Server) handleStageAction(sess *session, a *authenticatedSession, m protocol.StageAction) {
	st := s.presentations[a.roomID]
	if st == nil || sess.pictureParent != nil || (a.role != protocol.RoleHost && m.Action != "publish" && m.Action != "withdraw") {
		s.sendError(sess, "FORBIDDEN", "Stage action is not allowed")
		return
	}
	var err error
	switch m.Action {
	case "mode":
		if st.mode == m.Value {
			return
		}
		switch m.Value {
		case "watch":
			err = s.keepSource(st, "")
		case "single":
			if st.main == "" {
				err = s.addSource(a.roomID, a.peerID, st)
			} else {
				err = s.keepSource(st, st.main)
			}
		}
		if err == nil {
			st.queue = nil
			st.credentials = nil
			st.mode = m.Value
			st.watch = nil
		}
	case "main":
		if st.mode != "multi" || st.source(m.Value) == nil {
			return
		}
		st.main = m.Value
	case "publish":
		if st.mode != "multi" || st.source(a.peerID) != nil {
			return
		}
		if len(st.sources) >= 4 {
			s.sendError(sess, "FORBIDDEN", "最多同时共享四个画面")
			return
		}
		err = s.addSource(a.roomID, a.peerID, st)
	case "withdraw":
		if st.mode != "multi" {
			return
		}
		if p := st.source(a.peerID); p != nil {
			err = s.removeSource(st, p)
		}
	case "enqueue":
		if st.mode != "watch" {
			return
		}
		if len(st.queue)+len(m.Items) > 100 {
			s.sendError(sess, "FORBIDDEN", "Playlist limit is 100")
			return
		}
		if st.credentials == nil {
			st.credentials = make(map[string]string)
		}
		credential := m.Credential
		if m.Value != "" {
			parent := slices.IndexFunc(st.queue, func(i protocol.WatchItem) bool { return i.Folder && i.ID == m.Value })
			if parent < 0 {
				return
			}
			credential = st.credentials[m.Value]
		}
		for _, item := range m.Items {
			item.ID = opaqueID()
			item.Shared = credential != ""
			if item.Shared {
				st.credentials[item.ID] = credential
			}
			st.queue = append(st.queue, item)
		}
		if st.watch == nil {
			for _, item := range st.queue {
				if !item.Folder {
					st.selectItem(item, s.now())
					break
				}
			}
		}
	case "select", "remove":
		idx := slices.IndexFunc(st.queue, func(i protocol.WatchItem) bool { return i.ID == m.Value })
		if st.mode != "watch" || idx < 0 {
			return
		}
		if m.Action == "select" {
			if st.queue[idx].Folder {
				return
			}
			st.selectItem(st.queue[idx], s.now())
			st.watch.Playing = true
		} else {
			delete(st.credentials, m.Value)
			st.queue = slices.Delete(st.queue, idx, idx+1)
			if st.watch != nil && st.watch.Item == m.Value {
				st.watch = nil
				for i := range len(st.queue) {
					item := st.queue[(idx+i)%len(st.queue)]
					if !item.Folder {
						st.selectItem(item, s.now())
						break
					}
				}
			}
		}
	case "unshare":
		if st.mode != "watch" {
			return
		}
		if st.watch != nil && st.credentials[st.watch.Item] != "" {
			if st.watch.Playing {
				st.watch.Position += float64(max(0, s.now()-st.updated)) / 1000 * st.watch.Rate
			}
			st.updated = s.now()
			st.watch.Generation = opaqueID()
		}
		for i := range st.queue {
			st.queue[i].Shared = false
		}
		st.credentials = nil
	case "clear":
		if st.mode != "watch" {
			return
		}
		st.watch = nil
		st.queue = nil
		st.credentials = nil
	case "source":
		if st.mode != "watch" {
			return
		}
		st.watch = &protocol.WatchState{Rate: 1, URL: m.Value, Generation: opaqueID()}
		st.updated = s.now()
	case "rate", "play", "pause", "seek":
		if st.mode != "watch" || st.watch == nil || st.watch.Generation != m.Generation {
			return
		}
		st.watch.Position = m.Position
		st.updated = s.now()
		if m.Action == "rate" {
			st.watch.Rate = m.Rate
		} else if m.Action != "seek" {
			st.watch.Playing = m.Action == "play"
		}
	}
	if err != nil {
		s.sendError(sess, "SERVER_ERROR", "Picture room unavailable")
	}
	s.broadcastStage(a.roomID)
}

func (st *roomStage) selectItem(item protocol.WatchItem, now int64) {
	st.watch = &protocol.WatchState{Rate: 1, URL: item.URL, Item: item.ID, Generation: opaqueID()}
	st.updated = now
}

// CurrentWatchSource limits playback grants to the admitted member and current film.
func (s *Server) CurrentWatchSource(ticket, generation string) (string, string, bool) {
	if ticket == "" || generation == "" {
		return "", "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for member := range s.sessions.All() {
		a := member.authenticated
		if member.mediaTicket != ticket || a == nil || member.revoked || !member.open() || !s.isCurrentSession(member) {
			continue
		}
		st := s.presentations[a.roomID]
		if st != nil && st.watch != nil && st.watch.Generation == generation {
			return st.watch.URL, st.credentials[st.watch.Item], true
		}
	}
	return "", "", false
}

func (s *Server) joinPicture(sess *session, req *authRequest, p *pictureRoom) bool {
	for member := range s.sessions.All() {
		a := member.authenticated
		if a == nil || a.roomID != p.parent || !member.open() || member.revoked || !s.isCurrentSession(member) || member.pictureTickets[p.room.RoomID] == "" {
			continue
		}
		if req.role == protocol.RoleHost {
			if a.peerID != p.presenter || req.token != member.pictureTickets[p.room.RoomID] {
				continue
			}
			req.token = p.room.HostToken
		} else {
			if a.peerID == p.presenter || req.viewerGrant != member.pictureTickets[p.room.RoomID] {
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
	member.pictureTickets = nil
	for child := range s.sessions.All() {
		if child.pictureParent == member {
			child.close(websocket.StatusCode(protocol.SignalCloseSessionReplaced), "Room membership ended")
		}
	}
	if st := s.presentations[a.roomID]; st != nil {
		if p := st.source(a.peerID); p != nil {
			_ = s.removeSource(st, p)
			s.broadcastStage(a.roomID)
		}
	}
}

package protocol

type AssignPresenterMessage struct {
	Type   string `json:"type"`
	PeerID string `json:"peerId"`
}

func (AssignPresenterMessage) isClientMessage() {}

type PresenterStateMessage struct {
	Type   string `json:"type"`
	PeerID string `json:"peerId,omitempty"`
	RoomID string `json:"roomId,omitempty"`
	Role   Role   `json:"role,omitempty"`
	Ticket string `json:"ticket,omitempty"`
}

func (PresenterStateMessage) isServerMessage() {}

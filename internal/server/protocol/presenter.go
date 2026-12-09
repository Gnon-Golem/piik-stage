package protocol

import (
	"net/url"
	"strings"
)

type StageAction struct {
	Type       string  `json:"type"`
	Action     string  `json:"action"`
	Value      string  `json:"value,omitempty"`
	Generation string  `json:"generation,omitempty"`
	Position   float64 `json:"position,omitempty"`
}

func (StageAction) isClientMessage() {}
func (m StageAction) Valid() bool {
	switch m.Action {
	case "mode":
		return m.Value == "single" || m.Value == "multi" || m.Value == "watch"
	case "main":
		return ValidOpaqueID(m.Value)
	case "publish", "withdraw":
		return true
	case "source":
		u, err := url.Parse(m.Value)
		return err == nil && len(m.Value) <= 8192 && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(m.Value, "\r\n")
	case "play", "pause", "seek":
		return ValidOpaqueID(m.Generation) && m.Position >= 0 && m.Position <= 604800
	}
	return false
}

type StageSource struct {
	PeerID string `json:"peerId"`
	RoomID string `json:"roomId"`
	Role   Role   `json:"role"`
	Ticket string `json:"ticket"`
}
type WatchState struct {
	URL        string  `json:"url"`
	Generation string  `json:"generation"`
	Playing    bool    `json:"playing"`
	Position   float64 `json:"position"`
}

type AssignPresenterMessage struct {
	Type   string `json:"type"`
	PeerID string `json:"peerId"`
}

func (AssignPresenterMessage) isClientMessage() {}

type PresenterStateMessage struct {
	Mode    string        `json:"mode,omitempty"`
	Sources []StageSource `json:"sources,omitempty"`
	Watch   *WatchState   `json:"watch,omitempty"`
	Type    string        `json:"type"`
	PeerID  string        `json:"peerId,omitempty"`
	RoomID  string        `json:"roomId,omitempty"`
	Role    Role          `json:"role,omitempty"`
	Ticket  string        `json:"ticket,omitempty"`
}

func (PresenterStateMessage) isServerMessage() {}

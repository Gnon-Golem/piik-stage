package protocol

import (
	"net/url"
	"strings"
)

type StageAction struct {
	Items      []WatchItem `json:"items,omitempty"`
	Rate       float64     `json:"rate,omitempty"`
	Credential string      `json:"credential,omitempty"`
	Type       string      `json:"type"`
	Action     string      `json:"action"`
	Value      string      `json:"value,omitempty"`
	Generation string      `json:"generation,omitempty"`
	Position   float64     `json:"position,omitempty"`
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
	case "enqueue":
		if len(m.Items) == 0 || len(m.Items) > 100 || len(m.Credential) > 512 || strings.ContainsAny(m.Credential, ";\r\n ") {
			return false
		}
		for _, item := range m.Items {
			u, e := url.Parse(item.URL)
			if item.Folder && (e != nil || u.Host != "www.bilibili.com" || len(item.URL) > 200) {
				return false
			}
			if e != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || len(item.URL) > 8192 || len(item.Title) > 512 {
				return false
			}
		}
		return true
	case "select", "remove":
		return ValidOpaqueID(m.Value)
	case "clear", "unshare":
		return true
	case "source":
		u, err := url.Parse(m.Value)
		return err == nil && len(m.Value) <= 8192 && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(m.Value, "\r\n")
	case "rate":
		return ValidOpaqueID(m.Generation) && m.Position >= 0 && m.Position <= 604800 && m.Rate >= 0.5 && m.Rate <= 2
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
type WatchItem struct {
	ID     string `json:"id,omitempty"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Folder bool   `json:"folder,omitempty"`
	Shared bool   `json:"shared,omitempty"`
}
type WatchState struct {
	Rate        float64 `json:"rate"`
	Item        string  `json:"item,omitempty"`
	MediaTicket string  `json:"mediaTicket,omitempty"`
	URL         string  `json:"url"`
	Generation  string  `json:"generation"`
	Playing     bool    `json:"playing"`
	Position    float64 `json:"position"`
}

type AssignPresenterMessage struct {
	Type   string `json:"type"`
	PeerID string `json:"peerId"`
}

func (AssignPresenterMessage) isClientMessage() {}

type PresenterStateMessage struct {
	Queue   []WatchItem   `json:"queue,omitempty"`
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

package server

import (
	"errors"
	"time"

	"go-satranc/internal/realtime"
)

// PublicRooms returns a snapshot of every public room for the lobby list.
func (m *RoomManager) PublicRooms() []LobbyRoom {
	m.mu.RLock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, room := range m.rooms {
		if room.IsPublic {
			rooms = append(rooms, room)
		}
	}
	m.mu.RUnlock()

	out := make([]LobbyRoom, 0, len(rooms))
	for _, room := range rooms {
		room.mu.Lock()
		room.Game.mu.Lock()
		status := "Waiting"
		if room.Started {
			status = "Playing"
		}
		if room.Game.result.Over {
			status = "Finished"
		}
		item := LobbyRoom{
			ID:               room.ID,
			BaseSeconds:      room.Settings.BaseSeconds,
			IncrementSeconds: room.Settings.IncrementSeconds,
			Status:           status,
			MoveCount:        len(room.Game.san),
			SpectatorCount:   len(room.Spectators),
			Variant:          room.Settings.Variant,
		}
		room.Game.mu.Unlock()
		room.mu.Unlock()
		out = append(out, item)
	}
	return out
}

// RegisterSpectator creates a read-only watcher for a room.
func (m *RoomManager) RegisterSpectator(roomID string) (string, *RoomState, error) {
	room, ok := m.Get(roomID)
	if !ok {
		return "", nil, errors.New("room not found")
	}
	id := "spec-" + realtime.Secret()
	room.mu.Lock()
	if room.Spectators == nil {
		room.Spectators = make(map[string]time.Time)
	}
	room.Spectators[id] = time.Now()
	touchLocked(room)
	room.mu.Unlock()
	st, err := m.Snapshot(roomID, id)
	return id, st, err
}

func (m *RoomManager) UnregisterSpectator(roomID, id string) {
	if id == "" {
		return
	}
	room, ok := m.Get(roomID)
	if !ok {
		return
	}
	room.mu.Lock()
	delete(room.Spectators, id)
	touchLocked(room)
	room.mu.Unlock()
}

func (m *RoomManager) TouchSpectator(roomID, id string) {
	if id == "" {
		return
	}
	room, ok := m.Get(roomID)
	if !ok {
		return
	}
	room.mu.Lock()
	if _, watching := room.Spectators[id]; watching {
		room.Spectators[id] = time.Now()
		touchLocked(room)
	}
	room.mu.Unlock()
}

func (m *RoomManager) IsSpectator(roomID, id string) bool {
	room, ok := m.Get(roomID)
	if !ok {
		return false
	}
	room.mu.Lock()
	_, watching := room.Spectators[id]
	room.mu.Unlock()
	return watching
}

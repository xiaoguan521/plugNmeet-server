package models

import (
	"sync"
	"testing"

	"github.com/mynaparrot/plugnmeet-protocol/plugnmeet"
	"github.com/mynaparrot/plugnmeet-protocol/utils"
)

func newProbeCreateRoomReq(roomID string) *plugnmeet.CreateRoomReq {
	r := &plugnmeet.CreateRoomReq{
		RoomId: roomID,
		Metadata: &plugnmeet.RoomMetadata{
			RoomTitle: "probe",
			RoomFeatures: &plugnmeet.RoomCreateFeatures{
				AllowWebcams: true,
			},
		},
	}
	utils.PrepareDefaultRoomFeatures(r)
	utils.SetCreateRoomDefaultValues(r, 50, 30, []string{"jpg"})
	utils.SetRoomDefaultLockSettings(r)
	return r
}

func TestSetDefaultRoomSettings_UnsetFieldsRepeatedAndConcurrent(t *testing.T) {
	// Mirrors config.yaml without room_default_settings (both MaxParticipants and
	// MaxNumBreakoutRooms are nil). Must not panic or mutate shared settings across
	// repeated or concurrent calls.
	settings := &utils.RoomDefaultSettings{}

	for i := range 5 {
		req := newProbeCreateRoomReq("room-seq")
		setDefaultRoomSettings(settings, req)
		if req.EmptyTimeout == nil || *req.EmptyTimeout != 1800 {
			t.Fatalf("call %d: expected EmptyTimeout=1800, got %v", i+1, req.EmptyTimeout)
		}
		if settings.MaxNumBreakoutRooms != nil {
			t.Fatalf("call %d: shared settings.MaxNumBreakoutRooms was mutated to %d", i+1, *settings.MaxNumBreakoutRooms)
		}
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := newProbeCreateRoomReq("room-conc")
			setDefaultRoomSettings(settings, req)
		}()
	}
	wg.Wait()
}

func TestSetDefaultRoomSettings_MaxParticipantsDoesNotOverrideBreakoutLimit(t *testing.T) {
	settings := &utils.RoomDefaultSettings{
		MaxParticipants:     new(uint32(100)),
		MaxNumBreakoutRooms: new(uint32(4)),
	}

	req := newProbeCreateRoomReq("room-limits")
	req.Metadata.RoomFeatures.BreakoutRoomFeatures.AllowedNumberRooms = 10
	setDefaultRoomSettings(settings, req)

	if req.MaxParticipants == nil || *req.MaxParticipants != 100 {
		t.Fatalf("expected MaxParticipants=100, got %v", req.MaxParticipants)
	}
	if got := req.Metadata.RoomFeatures.BreakoutRoomFeatures.AllowedNumberRooms; got != 4 {
		t.Fatalf("expected AllowedNumberRooms clamped to 4, got %d", got)
	}
	if *settings.MaxNumBreakoutRooms != 4 {
		t.Fatalf("shared settings.MaxNumBreakoutRooms was mutated to %d", *settings.MaxNumBreakoutRooms)
	}
}

func TestSetDefaultRoomSettings_CapsBreakoutRoomsAt16(t *testing.T) {
	settings := &utils.RoomDefaultSettings{
		MaxNumBreakoutRooms: new(uint32(32)),
	}

	req := newProbeCreateRoomReq("room-cap")
	req.Metadata.RoomFeatures.BreakoutRoomFeatures.AllowedNumberRooms = 20
	setDefaultRoomSettings(settings, req)

	if got := req.Metadata.RoomFeatures.BreakoutRoomFeatures.AllowedNumberRooms; got != 16 {
		t.Fatalf("expected AllowedNumberRooms capped at 16, got %d", got)
	}
}

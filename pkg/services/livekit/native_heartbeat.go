package livekitservice

import (
	"context"
	"errors"
	"time"

	"github.com/livekit/protocol/livekit"
	"github.com/mynaparrot/plugnmeet-server/pkg/config"
)

// HasActiveNativeTwin checks the exact native participant, without falling back to the web twin.
func (s *LivekitService) HasActiveNativeTwin(roomID, userID, sid string) (bool, error) {
	identity := config.GetNativeTwinIdentity(userID)
	if identity == userID {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	p, err := s.lkc.GetParticipant(ctx, &livekit.RoomParticipantIdentity{Room: roomID, Identity: identity})
	if isParticipantNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// The publisher's Connected callback may run before LiveKit's ACTIVE update.
	// Retry only for this exact pending connection, never credit a pending ping.
	if sid != "" && p.GetIdentity() == identity && p.GetSid() == sid &&
		(p.GetState() == livekit.ParticipantInfo_JOINING || p.GetState() == livekit.ParticipantInfo_JOINED) {
		return false, errors.New("native participant is still connecting")
	}
	return activeNativeTwinMatches(p, identity, sid), nil
}

func activeNativeTwinMatches(p *livekit.ParticipantInfo, identity, sid string) bool {
	return p != nil && p.GetIdentity() == identity && p.GetState() == livekit.ParticipantInfo_ACTIVE &&
		(sid == "" || p.GetSid() == sid)
}

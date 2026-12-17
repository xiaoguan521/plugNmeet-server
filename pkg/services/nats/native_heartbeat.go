package natsservice

import (
	"strings"
	"time"

	"github.com/mynaparrot/plugnmeet-protocol/plugnmeet"
)

const nativeHeartbeatKey = "native_heartbeat"

// An ACTIVE LiveKit entry or a probe error can postpone a sweep, never a second
// deadline. In particular a stale participant cannot refresh its own clock.
func InNativePingGrace(now, last int64) bool {
	return last > 0 && now >= last && now-last <= (UserOnlineMaxPingDiff+30*time.Second).Milliseconds()
}

// Keep evidence of an authenticated native heartbeat separate from the shared
// last-ping clock. A browser PING must not extend the native disconnect guard.
func (s *NatsService) RecordNativeHeartbeat(roomID, userID, userSID, participantSID string) error {
	return s.UpdateUserKeyValue(roomID, userID, nativeHeartbeatKey, userSID+"/"+participantSID)
}

func (s *NatsService) RecentNativeParticipant(roomID, userID string) string {
	info, err := s.GetUserInfo(roomID, userID)
	if err != nil || info.GetClientType() != plugnmeet.ClientType_HYBRID_WEB {
		return ""
	}
	entry, err := s.GetUserKeyValue(roomID, userID, nativeHeartbeatKey)
	if err != nil || entry == nil {
		return ""
	}
	return recentNativeSID(info.GetUserSid(), string(entry.Value()), time.Since(entry.Created()))
}

func recentNativeSID(userSID, value string, age time.Duration) string {
	owner, sid, ok := strings.Cut(value, "/")
	if !ok || userSID == "" || owner != userSID || !strings.HasPrefix(sid, "PA_") || age < 0 || age > 45*time.Second {
		return ""
	}
	return sid
}

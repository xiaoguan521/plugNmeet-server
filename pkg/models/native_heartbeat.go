package models

import (
	"errors"
	"strconv"
	"time"

	"github.com/mynaparrot/plugnmeet-protocol/plugnmeet"
	natsservice "github.com/mynaparrot/plugnmeet-server/pkg/services/nats"
)

var ErrNativeHeartbeatInactive = errors.New("native meeting session is not active")

func (m *UserModel) RefreshNativeHeartbeat(roomID, userID, sid, token string, renew bool) (string, error) {
	info, err := m.natsService.GetUserInfo(roomID, userID)
	if err != nil {
		return "", err
	}
	if info.GetClientType() != plugnmeet.ClientType_HYBRID_WEB || info.GetUserSid() == "" || sid == "" {
		return "", ErrNativeHeartbeatInactive
	}
	active, err := m.lk.HasActiveNativeTwin(roomID, userID, sid)
	if err != nil {
		return "", err
	}
	if !active {
		return "", ErrNativeHeartbeatInactive
	}
	status, err := m.natsService.GetRoomUserStatus(roomID, userID)
	if err != nil {
		return "", err
	}
	if status != natsservice.UserStatusOnline || m.natsService.IsUserExistInBlockList(roomID, userID) {
		return "", ErrNativeHeartbeatInactive
	}
	// Do not credit a replacement meeting if the participant changed during the LiveKit lookup.
	current, err := m.natsService.GetUserInfo(roomID, userID)
	if err != nil {
		return "", err
	}
	if current.GetUserSid() != info.GetUserSid() {
		return "", ErrNativeHeartbeatInactive
	}
	if err = m.natsService.RecordNativeHeartbeat(roomID, userID, info.GetUserSid(), sid); err != nil {
		return "", err
	}
	if err = m.natsService.UpdateUserKeyValue(roomID, userID, natsservice.UserLastPingAt, strconv.FormatInt(time.Now().UnixMilli(), 10)); err != nil {
		return "", err
	}
	if renew {
		return m.am.RenewPNMToken(token, roomID, userID, 0)
	}
	return "", nil
}

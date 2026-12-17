package models

import (
	"context"
	"strings"
	"time"

	"github.com/mynaparrot/plugnmeet-protocol/plugnmeet"
	"github.com/mynaparrot/plugnmeet-server/pkg/config"
	natsservice "github.com/mynaparrot/plugnmeet-server/pkg/services/nats"
	"github.com/sirupsen/logrus"
)

// checkOnlineUsersStatus will compare last ping result
// and take the decision to update user's status
func (m *JanitorModel) checkOnlineUsersStatus() {
	log := m.logger.WithField("task", "checkOnlineUsersStatus")

	kl := m.js.KeyValueStoreNames(context.Background())
	for s := range kl.Name() {
		if !strings.HasPrefix(s, natsservice.ConsolidatedRoomBucketPrefix) {
			continue
		}
		roomId := strings.ReplaceAll(s, natsservice.ConsolidatedRoomBucketPrefix, "")
		if users, err := m.natsService.GetOnlineUsersId(roomId); err == nil && users != nil && len(users) > 0 {
			for _, u := range users {
				userLog := log.WithFields(logrus.Fields{
					"roomId": roomId,
					"userId": u,
				})
				if config.IsUserIdInternal(u) {
					// we won't get ping from internal user
					// so, we can't check from here.
					continue
				}
				lastPing := m.natsService.GetUserLastPing(roomId, u)
				maxDiff := natsservice.UserOnlineMaxPingDiff.Milliseconds()
				deadline := lastPing + maxDiff
				now := time.Now().UnixMilli()
				if lastPing == 0 || now > deadline {
					info, err := m.natsService.GetUserInfo(roomId, u)
					if err != nil {
						userLog.WithError(err).Warn("Could not verify user before ping timeout cleanup")
						continue
					}
					// CONNECT can arrive just before the very first PING. Use the
					// online transition as its fixed deadline anchor in that case.
					anchor := lastPing
					if lastPing == 0 {
						status, err := m.natsService.GetUserKeyValue(roomId, u, natsservice.UserStatusKey)
						if err != nil || status == nil || string(status.Value()) != natsservice.UserStatusOnline {
							continue
						}
						anchor = status.Created().UnixMilli()
						deadline = anchor + maxDiff
						if now <= deadline {
							continue
						}
					}
					// A media probe cannot reset the deadline.
					if info.GetClientType() == plugnmeet.ClientType_HYBRID_WEB && natsservice.InNativePingGrace(now, anchor) {
						active, probeErr := m.lk.HasActiveNativeTwin(roomId, u, "")
						if active || probeErr != nil {
							userLog.WithError(probeErr).Info("Deferring hybrid timeout within native heartbeat grace period")
							continue
						}
					}
					if m.natsService.GetUserLastPing(roomId, u) != lastPing {
						continue // A heartbeat arrived while we checked LiveKit.
					}
					userLog.WithFields(logrus.Fields{
						"lastPing":     time.UnixMilli(lastPing).Format(time.RFC3339),
						"now":          time.UnixMilli(now).Format(time.RFC3339),
						"diff_ms":      now - anchor,
						"threshold_ms": maxDiff,
						"over_by_ms":   now - deadline,
					}).Warn("user missed ping deadline, marking as offline")
					m.changeUserStatus(roomId, u)
				}
			}
		}
	}
}

func (m *JanitorModel) changeUserStatus(roomId, userId string) {
	// Set a terminal state before removing the media connections. A heartbeat is not rejoin.
	if err := m.um.markConnectedUserTerminated(roomId, userId); err != nil {
		m.logger.WithError(err).Warn("Could not mark expired session terminated")
		return
	}
	if _, err := m.lk.RemoveParticipant(roomId, userId); err != nil {
		m.logger.WithError(err).Warn("Failed to remove expired participant")
	}
}

package controllers

import (
	"errors"
	"regexp"

	"github.com/gofiber/fiber/v3"
	"github.com/mynaparrot/plugnmeet-protocol/plugnmeet"
	"github.com/mynaparrot/plugnmeet-server/pkg/models"
)

var nativeHeartbeatSID = regexp.MustCompile(`^PA_[A-Za-z0-9_-]{1,125}$`)

// HandleNativeHeartbeat only extends an active hybrid session, never joins one.
func (uc *UserController) HandleNativeHeartbeat(c fiber.Ctx) error {
	if fiber.Locals[plugnmeet.ClientType](c, "clientType") != plugnmeet.ClientType_HYBRID_WEB {
		return c.SendStatus(fiber.StatusForbidden)
	}
	sid := c.Get("X-Pnm-Participant-Sid")
	if !nativeHeartbeatSID.MatchString(sid) {
		return c.SendStatus(fiber.StatusBadRequest)
	}
	next, err := uc.UserModel.RefreshNativeHeartbeat(fiber.Locals[string](c, "roomId"),
		fiber.Locals[string](c, "requestedUserId"), sid, c.Get("Authorization"), c.Get("X-Pnm-Renew") == "1")
	if errors.Is(err, models.ErrNativeHeartbeatInactive) {
		return c.SendStatus(fiber.StatusConflict)
	}
	if err != nil {
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	c.Set("Cache-Control", "no-store")
	if next != "" {
		c.Set("X-Pnm-Token", next)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

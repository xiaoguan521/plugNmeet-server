package livekitservice

import (
	"errors"

	"github.com/twitchtv/twirp"
)

func isParticipantNotFound(err error) bool {
	var rpcErr twirp.Error
	return errors.As(err, &rpcErr) && rpcErr.Code() == twirp.NotFound
}

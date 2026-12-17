package livekitservice

import (
	"testing"

	"github.com/livekit/protocol/livekit"
)

func TestActiveNativeTwinMatches(t *testing.T) {
	for _, tt := range []struct {
		name     string
		state    livekit.ParticipantInfo_State
		identity string
		sid      string
		want     bool
	}{
		{"active exact session", livekit.ParticipantInfo_ACTIVE, "u-native", "PA_test", true},
		{"active no sid constraint for janitor", livekit.ParticipantInfo_ACTIVE, "u-native", "", true},
		{"late prior session", livekit.ParticipantInfo_ACTIVE, "u-native", "PA_old", false},
		{"web twin", livekit.ParticipantInfo_ACTIVE, "u", "PA_test", false},
		{"connecting twin", livekit.ParticipantInfo_JOINING, "u-native", "PA_test", false},
		{"stopped twin", livekit.ParticipantInfo_DISCONNECTED, "u-native", "PA_test", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := &livekit.ParticipantInfo{Identity: tt.identity, Sid: "PA_test", State: tt.state}
			if got := activeNativeTwinMatches(p, "u-native", tt.sid); got != tt.want {
				t.Fatalf("activeNativeTwinMatches = %v, want %v", got, tt.want)
			}
		})
	}
	if activeNativeTwinMatches(nil, "u-native", "") {
		t.Fatal("missing participant must never be active")
	}
}

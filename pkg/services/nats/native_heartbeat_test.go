package natsservice

import (
	"testing"
	"time"
)

func TestNativePingGraceIsFinite(t *testing.T) {
	const last = int64(1_000_000)
	for _, tt := range []struct {
		gap  int64
		want bool
	}{{143709, true}, {150000, true}, {150001, false}, {208709, false}, {-1, false}} {
		if got := InNativePingGrace(last+tt.gap, last); got != tt.want {
			t.Errorf("gap %d: got %t, want %t", tt.gap, got, tt.want)
		}
	}
	if InNativePingGrace(10, 0) {
		t.Fatal("an unknown timestamp must not grant a grace period")
	}
}

func TestDisconnectGuardRequiresRecentMatchingNativeHeartbeat(t *testing.T) {
	for _, tt := range []struct {
		value string
		age   time.Duration
		want  string
	}{
		{"session/PA_live", 45 * time.Second, "PA_live"},
		{"session/PA_live", 45*time.Second + time.Millisecond, ""},
		{"old/PA_live", time.Second, ""},
		{"session/", time.Second, ""},
		{"session/PA_live", -time.Second, ""},
	} {
		if got := recentNativeSID("session", tt.value, tt.age); got != tt.want {
			t.Errorf("value %q age %s: got %q", tt.value, tt.age, got)
		}
	}
}

func TestClientPingCannotRejoin(t *testing.T) {
	for status, want := range map[string]bool{
		UserStatusAdded: true, UserStatusOnline: true,
		UserStatusDisconnected: false, UserStatusOffline: false, UserStatusTerminated: false, "": false,
	} {
		if CanReceiveClientPing(status) != want {
			t.Errorf("status %q: expected ping permitted=%t", status, want)
		}
	}
}

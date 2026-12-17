package controllers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/livekit/protocol/livekit"
	"github.com/mynaparrot/plugnmeet-protocol/plugnmeet"
	"github.com/mynaparrot/plugnmeet-server/pkg/config"
	"github.com/mynaparrot/plugnmeet-server/pkg/models"
	lk "github.com/mynaparrot/plugnmeet-server/pkg/services/livekit"
	ns "github.com/mynaparrot/plugnmeet-server/pkg/services/nats"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/sirupsen/logrus"
	"google.golang.org/protobuf/proto"
)

// Launch an isolated JetStream, never use a configured deployment or its credentials.
func heartbeatJetStream(t *testing.T) jetstream.JetStream {
	t.Helper()
	bin, err := exec.LookPath("nats-server")
	if err != nil {
		t.Skip("install nats-server to run the heartbeat integration test")
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), bin, "-a", "127.0.0.1", "-p", "-1", "-js", "-sd", dir, "--ports_file_dir", dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	var ports struct{ Nats []string }
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		raw, _ := os.ReadFile(filepath.Join(dir, fmt.Sprintf("nats-server_%d.ports", cmd.Process.Pid)))
		if json.Unmarshal(raw, &ports) == nil && len(ports.Nats) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(ports.Nats) == 0 {
		t.Fatal("test JetStream did not start")
	}
	nc, err := nats.Connect(ports.Nats[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	return js
}

func TestNativeHeartbeatSession(t *testing.T) {
	js := heartbeatJetStream(t)
	const room, user, sid = "room", "android", "PA_mobile"
	var state atomic.Int32
	state.Store(int32(livekit.ParticipantInfo_JOINED))
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req livekit.RoomParticipantIdentity
		if proto.Unmarshal(b, &req) != nil || req.Room != room || req.Identity != user+"-native" {
			t.Errorf("unexpected participant lookup %q %q", req.Room, req.Identity)
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/protobuf")
		body, _ := proto.Marshal(&livekit.ParticipantInfo{Sid: sid, Identity: req.Identity, State: livekit.ParticipantInfo_State(state.Load())})
		_, _ = w.Write(body)
	}))
	defer media.Close()
	ttl := time.Hour
	secret := strings.Repeat("x", 32)
	app := &config.AppConfig{
		NatsInfo:    config.NatsInfo{DefaultTTL: &ttl},
		Client:      config.ClientInfo{ApiKey: "test", Secret: secret, TokenValidity: &ttl},
		LivekitInfo: config.LivekitInfo{Host: media.URL, ApiKey: "test", Secret: secret},
	}
	logger := logrus.New()
	ctx := t.Context()
	kv, err := js.CreateKeyValue(ctx, jetstream.KeyValueConfig{Bucket: ns.ConsolidatedRoomBucketPrefix + room})
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{ns.RoomIdKey: room, ns.RoomDbTableIdKey: "1", ns.RoomStatusKey: ns.RoomStatusActive} {
		if _, err := kv.PutString(ctx, ns.RoomInfoKeyPrefix+k, v); err != nil {
			t.Fatal(err)
		}
	}
	s := ns.New(ns.Args{Ctx: ctx, App: app, Js: js, Logger: logger})
	if err = s.AddUser(room, user, "A", false, false, &plugnmeet.UserMetadata{}, plugnmeet.ClientType_HYBRID_WEB); err != nil {
		t.Fatal(err)
	}
	setStatus := func(status string) {
		t.Helper()
		if err := s.UpdateUserStatus(room, user, status); err != nil {
			t.Fatal(err)
		}
	}
	l := lk.New(lk.Args{Ctx: ctx, App: app, Logger: logger})
	a := models.NewAuthModel(models.AuthModelArgs{App: app, NatsService: s, Logger: logger})
	u := models.NewUserModel(models.UserModelArgs{App: app, NatsService: s, Logger: logger, Lk: l, Am: a})
	n := models.NewNatsModel(models.NatsModelArgs{Ctx: ctx, App: app, NatsService: s, Logger: logger, Lk: l, UserModel: u})
	ac := &AuthController{AppConfig: app, AuthModel: a, NatsService: s}
	uc := &UserController{UserModel: u}
	api := fiber.New()
	api.Post("/api/nativeHeartbeat", ac.HandleVerifyHeaderToken, uc.HandleNativeHeartbeat)
	token := func(client plugnmeet.ClientType) string {
		tok, err := a.GeneratePNMJoinToken(&plugnmeet.PlugNmeetTokenClaims{RoomId: room, UserId: user, ClientType: client})
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	request := func(tok, participant string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/nativeHeartbeat", nil)
		req.Header.Set("Authorization", tok)
		req.Header.Set("X-Pnm-Participant-Sid", participant)
		req.Header.Set("X-Pnm-Renew", "1")
		res, err := api.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("status %d, want %d", res.StatusCode, want)
		}
		return res.Header.Get("X-Pnm-Token")
	}
	tok := token(plugnmeet.ClientType_HYBRID_WEB)
	request(tok, sid, 503) // Waiting for the signaling join.
	setStatus(ns.UserStatusOnline)
	request("invalid", sid, 401)
	request(token(plugnmeet.ClientType_WEB), sid, 403)
	request(tok, "", 400)
	request(tok, "PA_previous", 409)
	request(tok, sid, 503) // Exact participant exists but isn't ACTIVE yet.
	state.Store(int32(livekit.ParticipantInfo_ACTIVE))
	request(tok, "PA_previous", 409)
	if s.GetUserLastPing(room, user) != 0 {
		t.Fatal("rejected heartbeats updated the room")
	}
	next := request(tok, sid, 204)
	if next == "" || s.GetUserLastPing(room, user) == 0 || s.RecentNativeParticipant(room, user) != sid {
		t.Fatal("missing verified heartbeat or renewal")
	}
	request(next, sid, 204)
	n.OnAfterUserDisconnected(room, user, "handleUserConnectionEvent")
	if got, _ := s.GetRoomUserStatus(room, user); got != ns.UserStatusOnline {
		t.Fatalf("lost native publisher after signaling disconnect: %s", got)
	}
	setStatus(ns.UserStatusTerminated)
	before := s.GetUserLastPing(room, user)
	request(next, sid, 401)
	if _, err := a.RenewPNMToken(next, room, user, 0); err == nil {
		t.Fatal("terminated session was able to renew its token")
	}
	if err := s.UpdateUserStatus(room, user, ns.UserStatusOnline); err == nil {
		t.Fatal("old CONNECT restored a terminated session")
	}
	n.HandleClientPing(room, user)
	n.OnAfterUserDisconnected(room, user, "handleUserConnectionEvent")
	if got, _ := s.GetRoomUserStatus(room, user); got != ns.UserStatusTerminated || s.GetUserLastPing(room, user) != before {
		t.Fatal("stale heartbeat restored a terminated session")
	}

	if err := s.AddUser(room, user, "A", false, false, &plugnmeet.UserMetadata{}, plugnmeet.ClientType_HYBRID_WEB); err != nil {
		t.Fatal(err)
	}
	if s.RecentNativeParticipant(room, user) != "" || s.GetUserLastPing(room, user) != 0 {
		t.Fatal("a fresh admission inherited the previous heartbeat")
	}
	if err := s.TransitionUserStatus(room, user, ns.UserStatusDisconnected, ns.UserStatusOffline); err == nil {
		t.Fatal("old offline task overwrote a new login")
	}
	setStatus(ns.UserStatusOnline)
	for _, status := range []string{ns.UserStatusDisconnected, ns.UserStatusOffline} {
		setStatus(status)
		n.HandleClientPing(room, user)
		if got, _ := s.GetRoomUserStatus(room, user); got != status || s.GetUserLastPing(room, user) != 0 {
			t.Fatalf("late PING restored %s session", status)
		}
	}
	if err := s.TransitionUserStatus(room, user, ns.UserStatusOffline, ns.UserStatusOnline); err != nil {
		t.Fatalf("real reconnect was rejected: %v", err)
	}
	request(token(plugnmeet.ClientType_HYBRID_WEB), sid, 204)
}

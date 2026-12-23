package debug

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/sdktest"
	"github.com/Wailscord/app/sdk/snowflake"
)

func startExtension(t *testing.T, d *fakeDiscord, options ...sdktest.Option) (*sdktest.Client, *sdktest.Extension) {
	t.Helper()
	c := sdktest.New(t, d)
	return c, c.Start(sdktest.ReadManifest(t, "../manifest.json"), Start, options...)
}

func recentUntil(t *testing.T, e *sdktest.Extension, done func(RecentResult) bool) RecentResult {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		var got RecentResult
		if err := e.Call(t.Context(), MethodRecent, nil, &got); err != nil {
			t.Fatal(err)
		}
		if done(got) {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("recent = %+v", got)
		}
	}
}

func holds(names ...string) func(RecentResult) bool {
	return func(got RecentResult) bool {
		if len(got.Entries) != len(names) {
			return false
		}
		for i, e := range got.Entries {
			if e.Type != names[i] {
				return false
			}
		}
		return true
	}
}

func TestCapturePurge(t *testing.T) {
	for _, action := range []string{"logout", "disable", "disable and re-enable"} {
		t.Run(action, func(t *testing.T) {
			c, e := startExtension(t, newFake())
			c.Dispatch("MESSAGE_CREATE", map[string]string{"content": "before capture"})
			e.SetSetting(settingCaptureEvents, true)
			recentUntil(t, e, func(got RecentResult) bool { return got.Capturing })
			for ready := false; !ready; {
				c.Publish(sdk.TopicRequest, sdk.RequestTrace{Method: "GET", Route: "/users/@me"})
				ready = len(recentUntil(t, e, func(RecentResult) bool { return true }).Entries) > 0
			}
			c.Publish(sdk.TopicConnection, sdk.Connection{State: "disconnected"})
			c.Dispatch("MESSAGE_CREATE", map[string]string{"content": "old account"})
			recentUntil(t, e, func(got RecentResult) bool {
				return len(got.Entries) > 1 && got.Entries[0].Type == "MESSAGE_CREATE" && got.Entries[1].Type == "GET /users/@me"
			})

			c.Dispatch("MESSAGE_CREATE", map[string]string{"content": "old account"})
			switch action {
			case "logout":
				c.Publish(sdk.TopicConnection, sdk.Connection{State: "logged-out"})
				c.Dispatch("READY", map[string]any{"user": map[string]string{"id": "123"}})
				recentUntil(t, e, holds("READY"))
			case "disable":
				e.SetSetting(settingCaptureEvents, false)
				got := recentUntil(t, e, func(got RecentResult) bool { return !got.Capturing })
				if len(got.Entries) != 0 {
					t.Fatalf("after purge = %+v", got)
				}
			default:
				e.SetSetting(settingCaptureEvents, false)
				e.SetSetting(settingCaptureEvents, true)
				got := recentUntil(t, e, func(got RecentResult) bool {
					c.Dispatch("READY", map[string]string{})
					return got.Capturing && len(got.Entries) > 0 && got.Entries[0].Type == "READY"
				})
				for _, entry := range got.Entries {
					if entry.Type != "READY" {
						t.Fatalf("after purge = %+v", got)
					}
				}
			}
		})
	}
}

func TestCaptureSettingAtStart(t *testing.T) {
	c, e := startExtension(t, newFake(), sdktest.WithSetting(settingCaptureEvents, true))
	c.Dispatch("MESSAGE_CREATE", map[string]string{"content": "a < b", "token": "private"})
	got := recentUntil(t, e, holds("MESSAGE_CREATE"))
	var payload map[string]string
	if err := json.Unmarshal(got.Entries[0].Payload, &payload); err != nil || len(payload) != 1 || payload["content"] != "a < b" {
		t.Fatalf("payload = %s, %v", got.Entries[0].Payload, err)
	}
}

func TestExtension(t *testing.T) {
	d := guildFake()
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID, ParticipationDenied: true}
	d.put(`{"id":"600000000000000004","channel_id":"400000000000000002","content":"hi","flags":4,"author":{"id":"222222222222222222"}}`,
		sdk.EntityMessage, channelID, messageID)
	c, e := startExtension(t, d)
	call := func(method string, args, out any) {
		t.Helper()
		if err := e.Call(t.Context(), method, args, out); err != nil {
			t.Fatalf("%s: %v", method, err)
		}
	}
	var report struct {
		Source string
		Facts  []Fact
	}
	call(MethodInspect, InspectArgs{Kind: sdk.EntityMessage, IDs: []snowflake.ID{channelID, messageID}}, &report)
	if report.Source != "cache" || len(report.Facts) == 0 {
		t.Errorf("report = %+v", report)
	}
	var decoded SnowflakeReport
	call(MethodSnowflake, SnowflakeArgs{ID: meID}, &decoded)
	if decoded.WorkerID != 1 || decoded.Age == "" {
		t.Errorf("snowflake = %+v", decoded)
	}
	var b Breakdown
	call(MethodPermissions, PermissionsArgs{ChannelID: channelID}, &b)
	if b.GuildID != guildID || !b.CurrentUser {
		t.Errorf("breakdown = %+v", b)
	}
	var flags FlagField
	call(MethodFlags, map[string]string{"type": "user", "value": "512"}, &flags)
	if flagNames(flags) != "PREMIUM_EARLY_SUPPORTER" {
		t.Errorf("flags = %+v", flags)
	}
	if err := e.Call(t.Context(), "nope", nil, nil); !errors.Is(err, sdk.ErrUnknownMethod) {
		t.Errorf("unknown method: %v", err)
	}

	tool := sdk.ToolCall{Name: "inspect_resource", Targets: []sdk.ToolTarget{{Kind: sdk.EntityChannel, IDs: []snowflake.ID{channelID}, HistoryDenied: true}}}
	raw, err := e.CallTool(t.Context(), tool)
	if err != nil || !strings.Contains(string(raw), `"name":"general"`) || !strings.Contains(string(raw), "<#400000000000000002>") {
		t.Fatalf("tool = %s, %v", raw, err)
	}
	for _, hidden := range []string{"last_message_id", "permission_overwrites", "computed", "articipation"} {
		if strings.Contains(string(raw), hidden) {
			t.Errorf("tool shows %s: %s", hidden, raw)
		}
	}
	tool.Login = &sdk.Login{AccountID: otherID, Generation: 1}
	if raw, err := e.CallTool(t.Context(), tool); err == nil {
		t.Errorf("tool answered for another login: %s", raw)
	}

	user := sdk.Manifest{API: 1, ID: "user", Name: "User", Version: "1.0.0", Permissions: []sdk.Permission{sdk.PermServices}}
	c.Start(user, func(ctx context.Context, h *sdk.Host) error {
		var out SnowflakeReport
		err := h.CallService(ctx, serviceName, MethodSnowflake, SnowflakeArgs{ID: meID}, &out)
		if err == nil && out.ID != meID {
			t.Errorf("service = %+v", out)
		}
		return err
	})
}

func TestBuildsAsWebAssembly(t *testing.T) {
	out := filepath.Join(t.TempDir(), "backend.wasm")
	cmd := exec.Command("go", "build", "-o", out, "..")
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	if text, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	const limit = 12 << 20
	if info.Size() > limit {
		t.Errorf("module has %d bytes, limit %d", info.Size(), limit)
	}
}

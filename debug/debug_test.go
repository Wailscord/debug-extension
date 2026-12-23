package debug

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/sdktest"
)

func TestManifest(t *testing.T) {
	m := sdktest.ReadManifest(t, "../manifest.json")
	if m.ID != "debug" || !slices.Contains(m.Provides, serviceName) || !m.Supports(sdk.Android) {
		t.Errorf("manifest = %+v", m)
	}
	if len(m.Tools) != 1 {
		t.Fatalf("tools = %+v", m.Tools)
	}
	var input struct {
		Properties struct {
			Kind struct{ Enum []sdk.Entity }
		}
	}
	if err := json.Unmarshal(m.Tools[0].Input, &input); err != nil {
		t.Fatal(err)
	}
	kinds := slices.Sorted(slices.Values(input.Properties.Kind.Enum))
	if want := slices.Sorted(maps.Keys(idCounts)); !slices.Equal(kinds, want) {
		t.Errorf("tool accepts %v, the inspector knows %v", kinds, want)
	}
}

func TestSnowflakeMethod(t *testing.T) {
	insp := newFake().inspector()
	out, err := insp.Call(t.Context(), MethodSnowflake, json.RawMessage(`{"id":"175928847299117063"}`))
	if err != nil {
		t.Fatal(err)
	}
	got := out.(SnowflakeReport)
	want := time.Date(2016, 4, 30, 11, 18, 25, 796_000_000, time.UTC)
	if !got.Timestamp.Equal(want) || got.WorkerID != 1 || got.ProcessID != 0 || got.Increment != 7 {
		t.Errorf("snowflake = %+v; want %v worker 1 process 0 increment 7", got, want)
	}
	if got.AgeMs != testNow.Sub(want).Milliseconds() || !strings.HasPrefix(got.Age, "10y ") {
		t.Errorf("age = %d %q", got.AgeMs, got.Age)
	}
}

func TestDecodeFlags(t *testing.T) {
	tests := []struct {
		table   string
		value   uint64
		want    string
		unknown string
	}{
		{TableUser, 1 | 1<<6 | 1<<22, "STAFF,HYPESQUAD_ONLINE_HOUSE_1,ACTIVE_DEVELOPER", ""},
		{TableUser, 1<<50 | 1<<60, "COLLABORATOR", "1152921504606846976"},
		{TableMessage, 4 | 4096, "SUPPRESS_EMBEDS,SUPPRESS_NOTIFICATIONS", ""},
		{TableChannel, 2 | 1<<26, "PINNED,UNLISTED", ""},
		{TableMember, 1<<4 | 1<<10, "IS_GUEST,AUTOMOD_QUARANTINED_SERVER_TAG", ""},
		{TableRole, 1, "IN_PROMPT", ""},
		{TableAttachment, 8 | 32, "IS_SPOILER,IS_ANIMATED", ""},
		{TableSystemChannel, 1 | 8, "SUPPRESS_JOIN_NOTIFICATIONS,SUPPRESS_JOIN_NOTIFICATION_REPLIES", ""},
		{TableApplication, 1<<18 | 1<<23, "GATEWAY_MESSAGE_CONTENT,APPLICATION_COMMAND_BADGE", ""},
		{TablePermissions, 1<<3 | 1<<47, "ADMINISTRATOR", "140737488355328"},
		{TableUser, 0, "", ""},
	}
	for _, tt := range tests {
		got, err := DecodeFlags(tt.table, tt.value)
		if err != nil {
			t.Fatalf("DecodeFlags(%s) error = %v", tt.table, err)
		}
		if flagNames(got) != tt.want || got.Unknown != tt.unknown {
			t.Errorf("DecodeFlags(%s, %d) = %q unknown %q; want %q unknown %q",
				tt.table, tt.value, flagNames(got), got.Unknown, tt.want, tt.unknown)
		}
	}
	if _, err := DecodeFlags("nope", 1); err == nil {
		t.Error("DecodeFlags(nope) succeeded")
	}
}

func TestFlagsMethodAcceptsStringValue(t *testing.T) {
	out, err := newFake().inspector().Call(t.Context(), MethodFlags, json.RawMessage(`{"type":"user","value":"512"}`))
	if err != nil {
		t.Fatal(err)
	}
	f := out.(FlagField)
	if flagNames(f) != "PREMIUM_EARLY_SUPPORTER" || f.Flags[0].Label != "Early Supporter" {
		t.Errorf("flags = %+v", f)
	}
}

func TestFlagTablesHaveUniqueBits(t *testing.T) {
	for name, tbl := range flagTables {
		seen := map[uint8]bool{}
		for _, d := range tbl.Defs {
			if seen[d.Bit] || d.Bit > 63 {
				t.Errorf("table %s: bit %d is duplicated or out of range", name, d.Bit)
			}
			seen[d.Bit] = true
		}
	}
}

func TestUnknownMethod(t *testing.T) {
	_, err := newFake().inspector().Call(t.Context(), "nope", nil)
	if err == nil || !strings.Contains(err.Error(), sdk.ErrUnknownMethod.Error()) {
		t.Errorf("Call(nope) error = %v", err)
	}
}

func TestRecorder(t *testing.T) {
	r := newRecorder(3)
	record := func(name string) { recordDispatch(r, name, 42, `{"id":"1"}`) }
	record("MESSAGE_CREATE")
	if got := r.list(0, ""); got.Capturing || len(got.Entries) != 0 {
		t.Fatalf("disabled recorder kept %+v", got)
	}
	r.setEnabled(true)
	record("MESSAGE_CREATE")
	recordRequest(r, sdk.RequestTrace{Method: "GET", Route: "/users/@me", Status: 200})
	record("TYPING_START")
	record("READY")

	all := r.list(10, "")
	names := make([]string, 0, len(all.Entries))
	for _, e := range all.Entries {
		names = append(names, e.Type)
	}
	if got := strings.Join(names, ","); got != "READY,TYPING_START,GET /users/@me" {
		t.Errorf("entries = %s; want newest first, oldest evicted", got)
	}
	msgs := r.list(10, "request")
	if len(msgs.Entries) != 1 || msgs.Entries[0].Kind != "request" {
		t.Errorf("request filter = %+v", msgs.Entries)
	}
	ready := r.list(1, "READY").Entries
	if len(ready) != 1 || ready[0].GatewaySeq != 42 || string(ready[0].Payload) != `{"id":"1"}` {
		t.Errorf("READY entry = %+v", ready)
	}
	r.setEnabled(false)
	if got := r.list(0, ""); len(got.Entries) != 0 {
		t.Errorf("disabling kept %d entries", len(got.Entries))
	}
}

func TestHumanDuration(t *testing.T) {
	tests := map[time.Duration]string{
		0:                         "0s",
		90 * time.Second:          "1m 30s",
		26 * time.Hour:            "1d 2h",
		400 * 24 * time.Hour:      "1y 35d",
		-5 * time.Minute:          "in 5m",
		3*time.Hour + time.Second: "3h 1s",
	}
	for d, want := range tests {
		if got := humanDuration(d); got != want {
			t.Errorf("humanDuration(%v) = %q; want %q", d, got, want)
		}
	}
}

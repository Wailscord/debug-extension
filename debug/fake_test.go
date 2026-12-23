package debug

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/snowflake"
)

const (
	guildID   snowflake.ID = 197038439483310086
	meID      snowflake.ID = 175928847299117063
	otherID   snowflake.ID = 222222222222222222
	roleA     snowflake.ID = 300000000000000001
	channelID snowflake.ID = 400000000000000002
	threadID  snowflake.ID = 500000000000000003
	messageID snowflake.ID = 600000000000000004
)

var testNow = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

type fakeState struct {
	sdk.State
	me           json.RawMessage
	objects      map[string]json.RawMessage
	perms        map[snowflake.ID]uint64
	guildPerms   map[snowflake.ID]uint64
	visibleGuild snowflake.ID
	assetOwner   snowflake.ID
	channels     map[snowflake.ID]sdk.ChannelInfo
	lookups      []string
}

func objectKey(kind sdk.Entity, ids ...snowflake.ID) string {
	parts := []string{string(kind)}
	for _, id := range ids {
		parts = append(parts, id.String())
	}
	return strings.Join(parts, "/")
}

func (s *fakeState) Me() (json.RawMessage, bool) { return s.me, s.me != nil }

func (s *fakeState) CanViewGuild(id snowflake.ID) bool { return id == s.visibleGuild }

func (s *fakeState) Lookup(kind sdk.Entity, ids ...snowflake.ID) (json.RawMessage, bool) {
	key := objectKey(kind, ids...)
	s.lookups = append(s.lookups, key)
	raw, ok := s.objects[key]
	return raw, ok
}

func (s *fakeState) GuildExpression(kind sdk.Entity, id snowflake.ID) (json.RawMessage, snowflake.ID) {
	raw, _ := s.Lookup(kind, id, s.assetOwner)
	return raw, s.assetOwner
}

func (s *fakeState) ChannelInfo(id snowflake.ID) (sdk.ChannelInfo, bool) {
	c, ok := s.channels[id]
	return c, ok
}

func (s *fakeState) Permissions(id snowflake.ID) (uint64, bool) {
	v, ok := s.perms[id]
	return v, ok
}

func (s *fakeState) GuildPermissions(id snowflake.ID) (uint64, bool) {
	v, ok := s.guildPerms[id]
	return v, ok
}

type fakeDiscord struct {
	sdk.Discord
	state     *fakeState
	routes    map[string]json.RawMessage
	requests  []string
	login     sdk.Login
	onRequest func(context.Context)
}

func (d *fakeDiscord) Connected() bool { return true }

func (d *fakeDiscord) CurrentLogin() sdk.Login { return d.login }

func (d *fakeDiscord) Request(ctx context.Context, method, path string, query url.Values, _ json.RawMessage) (json.RawMessage, error) {
	if d.onRequest != nil {
		d.onRequest(ctx)
	}
	full := method + " " + path
	if len(query) > 0 {
		full += "?" + query.Encode()
	}
	d.requests = append(d.requests, full)
	if body, ok := d.routes[full]; ok {
		return body, nil
	}
	return nil, fmt.Errorf("404 %s", full)
}

func (d *fakeDiscord) GatewaySend(context.Context, int, any) error { return nil }

func (d *fakeDiscord) State() sdk.State { return d.state }

func newFake() *fakeDiscord {
	return &fakeDiscord{
		state: &fakeState{
			me:         json.RawMessage(`{"id":"175928847299117063","username":"me","mfa_enabled":false}`),
			objects:    map[string]json.RawMessage{},
			perms:      map[snowflake.ID]uint64{},
			guildPerms: map[snowflake.ID]uint64{},
			channels:   map[snowflake.ID]sdk.ChannelInfo{},
		},
		login:  sdk.Login{AccountID: meID, Generation: 1},
		routes: map[string]json.RawMessage{},
	}
}

func (d *fakeDiscord) put(raw string, kind sdk.Entity, ids ...snowflake.ID) {
	d.state.objects[objectKey(kind, ids...)] = json.RawMessage(raw)
}

func (d *fakeDiscord) inspector() *Inspector {
	insp := newInspector(d, newRecorder(8))
	insp.now = func() time.Time { return testNow }
	return insp
}

func mustInspect(t *testing.T, d *fakeDiscord, kind sdk.Entity, ids ...snowflake.ID) *Report {
	t.Helper()
	r, err := d.inspector().Inspect(t.Context(), InspectArgs{Kind: kind, IDs: ids})
	if err != nil {
		t.Fatalf("Inspect(%s, %v) error = %v", kind, ids, err)
	}
	return r
}

func findFlags(r *Report, path string) (FlagField, bool) {
	for _, f := range r.Flags {
		if f.Path == path {
			return f, true
		}
	}
	return FlagField{}, false
}

func flagNames(f FlagField) string {
	names := make([]string, 0, len(f.Flags))
	for _, fl := range f.Flags {
		names = append(names, fl.Name)
	}
	return strings.Join(names, ",")
}

func hasSnowflake(r *Report, path string, id snowflake.ID) bool {
	for _, s := range r.Snowflakes {
		if s.Path == path && s.ID == id {
			return true
		}
	}
	return false
}

func fact(r *Report, key string) string {
	for _, f := range r.Facts {
		if f.Key == key {
			return f.Value
		}
	}
	return ""
}

func hiddenSet(r *Report) map[string]bool {
	m := map[string]bool{}
	for _, h := range r.Hidden {
		m[h.Field] = true
	}
	return m
}

func recordDispatch(r *recorder, name string, seq int64, data string) {
	r.record(sdk.Event{Topic: sdk.TopicDispatch + name, Payload: json.RawMessage(fmt.Sprintf(`{"t":%q,"s":%d,"d":%s}`, name, seq, data))})
}

func recordRequest(r *recorder, trace any) {
	raw, err := json.Marshal(trace)
	if err != nil {
		panic(err)
	}
	r.record(sdk.Event{Topic: sdk.TopicRequest, Payload: raw})
}

func captured(name string, seq int64, data string) Entry {
	r := newRecorder(1)
	r.setEnabled(true)
	recordDispatch(r, name, seq, data)
	return r.list(0, "").Entries[0]
}

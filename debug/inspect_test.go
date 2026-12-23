package debug

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/snowflake"
)

const userJSON = `{"id":"222222222222222222","username":"other","global_name":"Other","discriminator":"0",
	"avatar":"a_0123456789abcdef","public_flags":4194368,"flags":4194368,"premium_type":2,"system":false,
	"avatar_decoration_data":{"asset":"a_deco","sku_id":"1144058844004233369"}}`

func TestInspectUser(t *testing.T) {
	d := newFake()
	d.put(userJSON, sdk.EntityUser, otherID)
	r := mustInspect(t, d, sdk.EntityUser, otherID)
	if r.Source != "cache" || r.Primary == nil || r.Primary.ID != otherID {
		t.Fatalf("report = %+v", r)
	}
	if !hasSnowflake(r, "id", otherID) || !hasSnowflake(r, "avatar_decoration_data.sku_id", 1144058844004233369) {
		t.Errorf("snowflakes = %+v", r.Snowflakes)
	}
	f, ok := findFlags(r, "public_flags")
	if !ok || f.Table != TableUser || flagNames(f) != "HYPESQUAD_ONLINE_HOUSE_1,ACTIVE_DEVELOPER" {
		t.Errorf("public_flags = %+v", f)
	}
	wantIdx := (uint64(otherID) >> 22) % 6
	if fact(r, "default_avatar_index") != formatBits(wantIdx) {
		t.Errorf("default avatar index = %s; want %d", fact(r, "default_avatar_index"), wantIdx)
	}
	if got := fact(r, "avatar_url"); got != "https://cdn.discordapp.com/avatars/222222222222222222/a_0123456789abcdef.gif?size=4096" {
		t.Errorf("avatar url = %s", got)
	}
	if fact(r, "mention") != "<@222222222222222222>" || fact(r, "age") == "" {
		t.Errorf("facts = %+v", r.Facts)
	}
}

func TestInspectUserServerTag(t *testing.T) {
	d := newFake()
	d.put(`{"id":"222222222222222222","primary_guild":{"identity_guild_id":"333333333333333333","badge":"abcdef"}}`, sdk.EntityUser, otherID)
	r := mustInspect(t, d, sdk.EntityUser, otherID)
	if got := fact(r, "guild_tag_badge_url"); got != "https://cdn.discordapp.com/clan-badges/333333333333333333/abcdef.png?size=4096" {
		t.Errorf("server tag badge = %q", got)
	}
}

func TestInspectOmitsNestedOwnership(t *testing.T) {
	d := newFake()
	d.put(`{"id":"222222222222222222","username":"other","entitlements":[{"id":"333333333333333333"}],
		"extra":{"entitlement":{"id":"333333333333333333"},"payment_source_id":"private","subscriptionId":"private",
			"connectedAccounts":[{"id":"444444444444444444","name":"private"}]}}`, sdk.EntityUser, otherID)
	report := mustInspect(t, d, sdk.EntityUser, otherID)
	if string(report.Raw) != `{"id":"222222222222222222","username":"other","extra":{}}` ||
		hasSnowflake(report, "entitlements[0].id", 333333333333333333) || hiddenSet(report)["entitlements"] ||
		hasSnowflake(report, "extra.connectedAccounts[0].id", 444444444444444444) {
		t.Fatalf("ownership leaked to the inspector: %+v", report)
	}
}

func TestInspectUserHidesFamilyDetails(t *testing.T) {
	d := newFake()
	const raw = `{"id":"222222222222222222","username":"other",
		"linked_users":[{"user_id":"333333333333333333","link_type":1,"link_status":2}],
		"verification_request_id":"444444444444444444","incodeParameters":{"interview_id":"555555555555555555"},
		"bio":"https://discord.com/feature/family-center/my-family/333333333333333333/private%2Fcode",
		"restricted_schedule":{"rules":[{"rule_id":"private-downtime","label":"private bedtime"}]}}`
	d.put(raw, sdk.EntityUser, otherID)
	report := mustInspect(t, d, sdk.EntityUser, otherID)
	if string(report.Raw) != `{"id":"222222222222222222","username":"other","bio":"https://discord.com[redacted]"}` {
		t.Fatalf("user projection = %s", report.Raw)
	}
	for _, field := range report.Hidden {
		if field.Field == "restricted_schedule" || field.Field == "linked_users" {
			t.Fatalf("family details in hidden fields: %+v", field)
		}
	}
	if hasSnowflake(report, "linked_users[0].user_id", 333333333333333333) ||
		hasSnowflake(report, "verification_request_id", 444444444444444444) ||
		hasSnowflake(report, "incodeParameters.interview_id", 555555555555555555) {
		t.Fatal("derived a snowflake from private family or verification data")
	}
}

func TestInspectHubInvites(t *testing.T) {
	d := newFake()
	const page = "discord.com/member-verification-for-hub"
	public := strings.Join([]string{
		"https://" + page + "/123", "https://not" + page + "/1/code", "https://example.com/" + page + "/1/code",
		"https://example.com/member-verification-for-hub/1/code", page + "/no/code", page + "/123456789012345678901/code",
		page + "/1/" + strings.Repeat("x", 129), page + "/1/code%2Fmore", page + "/1/code/extra",
	}, " ")
	code := strings.Repeat("x", 128)
	raw := `{"id":"222222222222222222","bio":"` + public + `","links":["discord://member-verification-for-hub/12345678901234567890/` + code + `","discord://-/member-verification-for-hub/1/AbC_9-X","https://www.discordapp.com/member-verification-for-hub/1/AbC_9-X/?source=hub"]}`
	d.put(raw, sdk.EntityUser, otherID)
	report := mustInspect(t, d, sdk.EntityUser, otherID)
	want := strings.ReplaceAll(strings.Replace(raw, "/"+code+`"`, `/[redacted]"`, 1), "AbC_9-X", "[redacted]")
	if string(report.Raw) != want {
		t.Fatalf("hub links = %s; want %s", report.Raw, want)
	}
}

func TestHiddenFields(t *testing.T) {
	d := newFake()
	d.put(userJSON, sdk.EntityUser, otherID)
	hidden := hiddenSet(mustInspect(t, d, sdk.EntityUser, otherID))
	for _, k := range []string{"id", "public_flags", "flags", "premium_type", "system"} {
		if !hidden[k] {
			t.Errorf("%s not reported hidden", k)
		}
	}
	for _, k := range []string{"username", "global_name", "avatar", "avatar_decoration_data"} {
		if hidden[k] {
			t.Errorf("%s reported hidden but the client shows it", k)
		}
	}
}

func TestInspectMessageFetchesWhenNotCached(t *testing.T) {
	d := newFake()
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID}
	d.routes["GET /channels/400000000000000002/messages?around=600000000000000004&limit=1"] = json.RawMessage(`[
		{"id":"600000000000000004","channel_id":"400000000000000002","content":"hi","flags":4100,"nonce":"123",
		"author":{"id":"222222222222222222","username":"other","public_flags":64},
		"mention_roles":["300000000000000001"],
		"attachments":[{"id":"700000000000000005","filename":"a.png","flags":8}]}]`)
	r := mustInspect(t, d, sdk.EntityMessage, channelID, messageID)
	if r.Source != "rest" || r.Route != "/channels/400000000000000002/messages" {
		t.Errorf("source = %s %s", r.Source, r.Route)
	}
	checks := map[string]string{
		"flags":                "SUPPRESS_EMBEDS,SUPPRESS_NOTIFICATIONS",
		"author.public_flags":  "HYPESQUAD_ONLINE_HOUSE_1",
		"attachments[0].flags": "IS_SPOILER",
	}
	for path, want := range checks {
		if f, ok := findFlags(r, path); !ok || flagNames(f) != want {
			t.Errorf("flags at %s = %+v; want %s", path, f, want)
		}
	}
	if !hasSnowflake(r, "author.id", otherID) || !hasSnowflake(r, "mention_roles[0]", roleA) ||
		!hasSnowflake(r, "attachments[0].id", 700000000000000005) {
		t.Errorf("snowflakes = %+v", r.Snowflakes)
	}
	if got := fact(r, "jump_link"); got != "https://discord.com/channels/197038439483310086/400000000000000002/600000000000000004" {
		t.Errorf("jump link = %s", got)
	}
	if h := hiddenSet(r); !h["nonce"] || !h["flags"] || h["content"] {
		t.Errorf("hidden = %v", h)
	}
}

func TestInspectMessageAccess(t *testing.T) {
	const body = `{"id":"600000000000000004","channel_id":"400000000000000002","content":"private","attachments":[{"id":"7","filename":"notes.txt"}]}`
	for _, args := range []InspectArgs{
		{Kind: sdk.EntityMessage, IDs: []snowflake.ID{channelID, messageID}},
		{Kind: sdk.EntityAttachment, IDs: []snowflake.ID{channelID, messageID, 7}, ScalarFields: []string{"id", "filename"}},
	} {
		t.Run(string(args.Kind), func(t *testing.T) {
			d := newFake()
			insp := d.inspector()
			deny := func(ctx context.Context) {
				t.Helper()
				if report, err := insp.Inspect(ctx, args); err == nil || report != nil {
					t.Fatalf("unexpected access: %+v, %v", report, err)
				}
			}
			d.put(body, sdk.EntityMessage, channelID, messageID)
			deny(t.Context())
			for _, room := range []sdk.ChannelInfo{
				{ID: channelID, HistoryDenied: true}, {ID: channelID, ViewDenied: true}, {ID: threadID},
			} {
				d.state.channels[channelID] = room
				deny(t.Context())
			}
			clear(d.state.objects)
			d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, HistoryDenied: true}
			deny(t.Context())
			room := sdk.ChannelInfo{ID: channelID, GuildID: guildID}
			d.state.channels[channelID] = room
			deny(sdk.WithLogin(t.Context(), sdk.Login{AccountID: meID, Generation: 2}))
			if len(d.requests) != 0 {
				t.Fatalf("denied inspection tried REST: %v", d.requests)
			}
			d.routes["GET /channels/400000000000000002/messages?around=600000000000000004&limit=1"] = json.RawMessage("[" + body + "]")
			for _, revoke := range []func(){
				func() { delete(d.state.channels, channelID) },
				func() { d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, HistoryDenied: true} },
				func() { d.login.Generation++ },
			} {
				d.state.channels[channelID] = room
				d.onRequest = func(ctx context.Context) {
					if login, pinned := sdk.LoginOf(ctx); !pinned || login != d.login {
						t.Fatal("request not pinned to the current login")
					}
					revoke()
				}
				deny(t.Context())
			}
			if len(d.requests) != 3 {
				t.Fatalf("expected a lookup during each change, got %v", d.requests)
			}
		})
	}
}

func TestInspectSharedTheme(t *testing.T) {
	d := newFake()
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID}
	const msg = `{"id":"600000000000000004","channel_id":"400000000000000002","shared_client_theme":`
	for _, tc := range []struct{ raw, mode, colors, intensity, angle string }{
		{`{"colors":["ffffff","738aed"],"base_mix":0,"base_theme":2,"gradient_angle":270}`, "Light", "#ffffff, #738aed", "0%", "270°"},
		{`{"colors":["000000"],"base_mix":100,"base_theme":0}`, "Dark", "#000000", "100%", ""},
		{`{"colors":["invalid"],"base_mix":75,"base_theme":2}`, "", "", "", ""},
		{`{"colors":["123456"],"base_mix":"25","base_theme":2}`, "", "", "", ""},
	} {
		d.put(msg+tc.raw+"}", sdk.EntityMessage, channelID, messageID)
		r := mustInspect(t, d, sdk.EntityMessage, channelID, messageID)
		if fact(r, "theme_mode") != tc.mode || fact(r, "theme_colors") != tc.colors ||
			fact(r, "theme_intensity") != tc.intensity || fact(r, "theme_angle") != tc.angle {
			t.Errorf("%s: unexpected facts %+v", tc.raw, r.Facts)
		}
		projected, err := d.inspector().Inspect(t.Context(), InspectArgs{Kind: r.Kind, IDs: r.IDs, ScalarFields: []string{"id", "flags"}})
		if err != nil || fact(projected, "theme_colors") != "" || strings.Contains(string(projected.Raw), "shared_client_theme") {
			t.Fatalf("palette escaped scalar projection: %+v (%v)", projected, err)
		}
	}
}

func TestInspectGameInvite(t *testing.T) {
	d := newFake()
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID}
	const msg = `{"id":"600000000000000004","channel_id":"400000000000000002","timestamp":"2020-01-01T00:00:00Z",
		"activity":{"type":5,"party_id":"private","secrets":{"join":"private"},"session_id":"private"},
		"application":{"id":"42","name":"Arcade","metadata":{"button_urls":["private"]}}}`
	d.put(msg, sdk.EntityMessage, channelID, messageID)
	r := mustInspect(t, d, sdk.EntityMessage, channelID, messageID)
	encoded, err := json.Marshal(r)
	if err != nil || strings.Contains(string(encoded), "private") || !strings.Contains(string(r.Raw), "Arcade") ||
		fact(r, "game_action") != "Ask to Join" || fact(r, "game_invite_expires_at") != "2019-07-14T18:25:47.461Z" {
		t.Fatalf("unexpected game invitation report: %s (%v)", encoded, err)
	}
	projected, err := d.inspector().Inspect(t.Context(), InspectArgs{Kind: r.Kind, IDs: r.IDs, ScalarFields: []string{"id", "flags"}})
	if err != nil || fact(projected, "game_action") != "" || fact(projected, "game_invite_expires_at") != "" {
		t.Fatalf("game data escaped scalar projection: %+v (%v)", projected, err)
	}
}

func TestEphemeralInspectionIsLocal(t *testing.T) {
	checkLocalInspection(t, `"4294967360"`)
}

func TestHiddenSuspendedInspectionIsLocal(t *testing.T) {
	checkLocalInspection(t, `131072`)
}

func checkLocalInspection(t *testing.T, flags string) {
	t.Helper()
	d := newFake()
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID}
	parent := `{"id":"600000000000000004","channel_id":"400000000000000002","flags":` + flags + `,"content":"personal","attachments":[{"id":"700000000000000005","filename":"personal.txt"}]}`
	d.routes["GET /channels/400000000000000002/messages?around=600000000000000004&limit=1"] = json.RawMessage("[" + parent + "]")
	for _, source := range []string{"rest", "cache"} {
		if source == "cache" {
			d.put(parent, sdk.EntityMessage, channelID, messageID)
		}
		local := mustInspect(t, d, sdk.EntityMessage, channelID, messageID)
		file := mustInspect(t, d, sdk.EntityAttachment, channelID, messageID, 700000000000000005)
		if string(local.Raw) != parent || file.Primary == nil || file.Primary.ID != 700000000000000005 {
			t.Fatalf("%s: incomplete local inspection", source)
		}
		for _, report := range []*Report{local, file} {
			args := InspectArgs{Kind: report.Kind, IDs: report.IDs, ScalarFields: []string{"id", "filename"}}
			if scoped, err := d.inspector().Inspect(t.Context(), args); err == nil || scoped != nil {
				t.Fatalf("%s: exposed private %s: %v", source, report.Kind, scoped)
			}
		}
	}
}

func TestInspectAttachment(t *testing.T) {
	d := newFake()
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID}
	const item = `{"id":"700000000000000005","filename":"x.png","flags":8,"content_scan_version":3}`
	const parent = `{"id":"600000000000000004","channel_id":"400000000000000002","content":"private","attachments":[{"id":"12"},` + item + `]}`
	d.routes["GET /channels/400000000000000002/messages?around=600000000000000004&limit=1"] = json.RawMessage("[" + parent + "]")
	r := mustInspect(t, d, sdk.EntityAttachment, channelID, messageID, 700000000000000005)
	if r.Source != "rest" || string(r.Raw) != item || r.Primary == nil || r.Primary.ID != 700000000000000005 || fact(r, "created") == "" {
		t.Fatalf("attachment report = %+v", r)
	}
	if f, ok := findFlags(r, "flags"); !ok || f.Table != TableAttachment || flagNames(f) != "IS_SPOILER" {
		t.Errorf("attachment flags = %+v", f)
	}
	if hidden := hiddenSet(r); !hidden["content_scan_version"] || hidden["filename"] {
		t.Errorf("hidden = %v", hidden)
	}
	d.put(parent, sdk.EntityMessage, channelID, messageID)
	projected, err := d.inspector().Inspect(t.Context(), InspectArgs{Kind: r.Kind, IDs: r.IDs, ScalarFields: []string{"id", "flags"}})
	if err != nil || projected.Source != "cache" || string(projected.Raw) != `{"id":"700000000000000005","flags":8}` {
		t.Fatalf("selected fields = %+v, %v", projected, err)
	}
	d.put(`{"id":"600000000000000004","channel_id":"300","attachments":[`+item+`]}`, sdk.EntityMessage, channelID, messageID)
	if _, err := d.inspector().Inspect(t.Context(), InspectArgs{Kind: r.Kind, IDs: r.IDs}); err == nil {
		t.Fatal("accepted attachment from another channel")
	}
}

func TestInspectChannel(t *testing.T) {
	d := guildFake()
	r := mustInspect(t, d, sdk.EntityChannel, channelID)
	if f, ok := findFlags(r, "flags"); !ok || f.Table != TableChannel || flagNames(f) != "PINNED" {
		t.Errorf("channel flags = %+v", f)
	}
	var deny string
	for _, p := range r.Permissions {
		if p.Path == "permission_overwrites[0].deny" && len(p.Names) == 1 {
			deny = p.Names[0]
		}
	}
	if deny != "SEND_MESSAGES" {
		t.Errorf("permissions = %+v", r.Permissions)
	}
	if r.Computed == nil || r.Computed.ChannelID != channelID || r.ComputedError != "" {
		t.Errorf("computed = %+v (%s)", r.Computed, r.ComputedError)
	}
	if fact(r, "mention") != "<#400000000000000002>" || fact(r, "last_message_at") == "" {
		t.Errorf("facts = %+v", r.Facts)
	}
}

func TestInspectAssignedApplication(t *testing.T) {
	d := guildFake()
	const path = "/applications/222222222222222222/public"
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID, Type: 21, ApplicationID: otherID}
	d.put(`{"id":"400000000000000002","type":21,"guild_id":"197038439483310086","application_id":"222222222222222222"}`, sdk.EntityChannel, channelID)
	for _, tc := range []struct{ fields, key, value, names string }{
		{`"flags":4096`, "flags", "4096", "GATEWAY_PRESENCE"},
		{`"flags":4096,"flags_new":null`, "flags", "4096", "GATEWAY_PRESENCE"},
		{`"flags":4096,"flags_new":"0"`, "flags_new", "0", ""},
		{`"flags":4096,"flags_new":"9223376434901286912"`, "flags_new", "9223376434901286912", "DM_OPENS_ACTIVITY"},
	} {
		d.routes["GET "+path] = json.RawMessage(`{"id":"222222222222222222","name":"Builder","is_discoverable":false,"max_participants":4,
			"bot":{"id":"175928847299117063"},"custom_install_url":"private","team":"private","storefront_available":true,` + tc.fields + `}`)
		r := mustInspect(t, d, sdk.EntityApplication, channelID, otherID)
		if r.Source != "rest" || r.Route != path || r.Primary == nil || r.Primary.ID != otherID || fact(r, "created") == "" {
			t.Fatalf("profile identity: %+v", r)
		}
		flags, ok := findFlags(r, tc.key)
		if !ok || len(r.Flags) != 1 || flags.Value != tc.value || flags.Table != TableApplication || flagNames(flags) != tc.names {
			t.Fatalf("%s: %+v", tc.fields, r.Flags)
		}
		hidden := hiddenSet(r)
		report, err := json.Marshal(r)
		if err != nil || strings.Contains(string(report), "private") || len(r.Snowflakes) != 1 || !hidden[tc.key] || hidden["name"] ||
			!strings.Contains(string(r.Raw), `"is_discoverable":false`) || !strings.Contains(string(r.Raw), `"storefront_available":true`) {
			t.Fatalf("profile fields: %s (%v)", report, err)
		}
		args := InspectArgs{Kind: sdk.EntityApplication, IDs: []snowflake.ID{channelID, otherID}, ScalarFields: []string{"name", "team"}}
		restricted, err := d.inspector().Inspect(t.Context(), args)
		if err != nil || string(restricted.Raw) != `{"name":"Builder"}` || len(restricted.Flags) != 0 || len(restricted.Facts) != 0 || restricted.Primary != nil {
			t.Fatalf("restricted profile = %+v (%v)", restricted, err)
		}
	}
}

func TestInspectAssignedVoiceApp(t *testing.T) {
	d := guildFake()
	room := sdk.ChannelInfo{ID: channelID, GuildID: guildID, Type: 2, ApplicationID: otherID}
	d.state.channels[channelID] = room
	const voice = `{"id":"400000000000000002","type":2,"guild_id":"197038439483310086","application_id":"222222222222222222"}`
	d.put(voice, sdk.EntityChannel, channelID)
	d.routes["GET /applications/222222222222222222/public"] = json.RawMessage(`{"id":"222222222222222222","name":"Sketch Pad"}`)
	app := mustInspect(t, d, sdk.EntityApplication, channelID, otherID)
	channel := mustInspect(t, d, sdk.EntityChannel, channelID)
	if created := fact(app, "created"); created == "" || created != fact(channel, "application_created") || created == fact(channel, "created") {
		t.Fatal("the assigned app's creation time did not follow its own snowflake")
	}
	d.onRequest = func(context.Context) {
		room.Type = 21
		d.state.channels[channelID] = room
		d.put(strings.Replace(voice, `"type":2`, `"type":21`, 1), sdk.EntityChannel, channelID)
	}
	args := InspectArgs{Kind: sdk.EntityApplication, IDs: []snowflake.ID{channelID, otherID}}
	if report, err := d.inspector().Inspect(t.Context(), args); err == nil || report != nil {
		t.Fatal("a replacement room kept a pending voice application report")
	}
}

func TestInspectApplicationRequiresCurrentAssignment(t *testing.T) {
	d := guildFake()
	room := sdk.ChannelInfo{ID: channelID, GuildID: guildID, Type: 21, ApplicationID: otherID}
	d.state.channels[channelID] = room
	const path = "GET /applications/222222222222222222/public"
	const profile = `{"id":"222222222222222222","name":"private"}`
	d.routes[path] = json.RawMessage(profile)
	denied := func(ids ...snowflake.ID) {
		t.Helper()
		r, err := d.inspector().Inspect(t.Context(), InspectArgs{Kind: sdk.EntityApplication, IDs: ids})
		if r != nil || err == nil || strings.Contains(err.Error(), "private") {
			t.Fatalf("unexpected report or error: %v, %v", r, err)
		}
	}
	denied(channelID, otherID)
	d.put(`{"id":"400000000000000002","type":21,"guild_id":"197038439483310086","application_id":"222222222222222222"}`, sdk.EntityChannel, channelID)
	denied(otherID)
	denied(channelID, meID)
	denied(channelID, otherID, guildID)
	d.state.visibleGuild = 0
	denied(channelID, otherID)
	d.state.visibleGuild = guildID
	room.ViewDenied = true
	d.state.channels[channelID] = room
	denied(channelID, otherID)
	if len(d.requests) != 0 {
		t.Fatalf("unassigned request: %v", d.requests)
	}
	room.ViewDenied = false
	d.state.channels[channelID] = room
	for _, body := range []string{
		`{"id":"175928847299117063","name":"private"}`,
		`{"id":"222222222222222222","id":"175928847299117063"}`,
		`{"id":"222222222222222222","flags":512,"flags_new":"18446744073709551616"}`,
	} {
		d.routes[path] = json.RawMessage(body)
		denied(channelID, otherID)
	}
	d.routes[path] = json.RawMessage(profile)
	for _, change := range []string{"reassigned", "hidden", "offline"} {
		d.state.channels[channelID] = room
		d.onRequest = func(context.Context) {
			next := room
			switch change {
			case "reassigned":
				next.ApplicationID = meID
			case "hidden":
				next.ViewDenied = true
			case "offline":
				d.state.visibleGuild = 0
			}
			d.state.channels[channelID] = next
		}
		denied(channelID, otherID)
	}
	if len(d.requests) != 6 {
		t.Fatalf("requests = %v", d.requests)
	}
}

func TestInspectAppAndSpaceChannels(t *testing.T) {
	d := guildFake()
	room := sdk.ChannelInfo{ID: channelID, GuildID: guildID, Type: 21, ApplicationID: otherID}
	d.state.channels[channelID] = room
	d.put(`{"id":"400000000000000002","type":21,"guild_id":"197038439483310086","application_id":"222222222222222222"}`, sdk.EntityChannel, channelID)
	r := mustInspect(t, d, sdk.EntityChannel, channelID)
	if fact(r, "type") != "GUILD_APP (21)" || fact(r, "application_created") == "" || !hasSnowflake(r, "application_id", otherID) {
		t.Fatalf("app binding: %+v", r.Facts)
	}
	args := InspectArgs{Kind: sdk.EntityChannel, IDs: []snowflake.ID{channelID}, ScalarFields: []string{"id", "type"}, ChannelApplication: otherID}
	if projected, err := d.inspector().Inspect(t.Context(), args); err != nil || fact(projected, "application_created") != "" || hasSnowflake(projected, "application_id", otherID) {
		t.Fatalf("excluded application projected: %+v, %v", projected, err)
	}
	room.ViewDenied = true
	d.state.channels[channelID] = room
	if _, err := d.inspector().Inspect(t.Context(), args); err == nil {
		t.Fatal("inaccessible App Channel returned a report")
	}
	room.ViewDenied, room.ApplicationID = false, meID
	d.state.channels[channelID] = room
	args.ChannelApplication = meID
	if _, err := d.inspector().Inspect(t.Context(), args); err == nil {
		t.Fatal("stale cached assignment returned a report")
	}
	room.Type, room.ApplicationID = 20, 0
	d.state.channels[channelID] = room
	d.put(`{"id":"400000000000000002","type":20,"guild_id":"197038439483310086"}`, sdk.EntityChannel, channelID)
	r = mustInspect(t, d, sdk.EntityChannel, channelID)
	if fact(r, "type") != "GUILD_SPACE (20)" || fact(r, "application_created") != "" {
		t.Fatalf("space channel: %+v", r.Facts)
	}
}

func TestInspectForumDefaults(t *testing.T) {
	for _, tc := range []struct {
		fields, layout, order, matching string
	}{
		{`"type":15,"default_forum_layout":0,"default_sort_order":null`, "List", "Recent Activity", "Match Some"},
		{`"type":15,"default_forum_layout":2,"default_sort_order":1,"default_tag_setting":"match_all"`, "Gallery", "Creation Time", "Match All"},
		{`"type":16,"default_forum_layout":1`, "Gallery", "Recent Activity", "Match Some"},
		{`"type":15,"flags":"4194304","default_forum_layout":1`, "Gallery", "Creation Time", "Match Some"},
	} {
		d := guildFake()
		d.put(`{"id":"400000000000000002",`+tc.fields+`}`, sdk.EntityChannel, channelID)
		r := mustInspect(t, d, sdk.EntityChannel, channelID)
		if fact(r, "default_forum_layout") != tc.layout || fact(r, "default_sort_order") != tc.order ||
			fact(r, "default_tag_setting") != tc.matching || hiddenSet(r)["default_tag_setting"] {
			t.Errorf("%s: facts = %+v, hidden = %+v", tc.fields, r.Facts, r.Hidden)
		}
		args := InspectArgs{Kind: r.Kind, IDs: r.IDs, ScalarFields: []string{"id", "type"}}
		filtered, err := d.inspector().Inspect(t.Context(), args)
		if err != nil || fact(filtered, "default_forum_layout") != "" || fact(filtered, "default_tag_setting") != "" || fact(filtered, "default_sort_order") != "" {
			t.Fatalf("unexpected defaults for a restricted projection: %+v, %v", filtered, err)
		}
	}
}

func TestInspectGuild(t *testing.T) {
	d := guildFake()
	r := mustInspect(t, d, sdk.EntityGuild, guildID)
	if f, ok := findFlags(r, "system_channel_flags"); !ok || flagNames(f) != "SUPPRESS_JOIN_NOTIFICATIONS,SUPPRESS_JOIN_NOTIFICATION_REPLIES" {
		t.Errorf("system channel flags = %+v", f)
	}
	if f, ok := findFlags(r, "roles[1].flags"); !ok || f.Table != TableRole || flagNames(f) != "IN_PROMPT" {
		t.Errorf("role flags = %+v", f)
	}
	if r.Computed == nil || r.Computed.ChannelID != 0 || r.Computed.Value != formatBits(68608|8192) {
		t.Errorf("computed = %+v", r.Computed)
	}
	if want := []string{objectKey(sdk.EntityGuild, guildID), objectKey(sdk.EntityMember, guildID, meID)}; !slices.Equal(d.state.lookups, want) {
		t.Errorf("lookups = %v, want %v", d.state.lookups, want)
	}
	if h := hiddenSet(r); !h["features"] || !h["nsfw_level"] || h["name"] {
		t.Errorf("hidden = %v", h)
	}
}

func TestInspectMember(t *testing.T) {
	d := guildFake()
	r := mustInspect(t, d, sdk.EntityMember, guildID, meID)
	if f, ok := findFlags(r, "flags"); !ok || f.Table != TableMember || flagNames(f) != "COMPLETED_ONBOARDING" {
		t.Errorf("member flags = %+v", f)
	}
	if r.Computed == nil || r.Computed.UserID != meID || !r.Computed.MemberCached {
		t.Errorf("computed = %+v", r.Computed)
	}
	if fact(r, "joined_at") == "" || fact(r, "member_for") == "" {
		t.Errorf("facts = %+v", r.Facts)
	}
	if h := hiddenSet(r); !h["flags"] || !h["deaf"] || h["roles"] {
		t.Errorf("hidden = %v", h)
	}
}

func TestInspectRoleFetchesWhenNotCached(t *testing.T) {
	d := newFake()
	d.state.visibleGuild = guildID
	d.routes["GET /guilds/197038439483310086/roles/300000000000000001"] = json.RawMessage(
		`{"id":"300000000000000001","name":"Mods","color":15158332,"permissions":"8200","flags":1,"tags":{"bot_id":"222222222222222222"}}`)
	r := mustInspect(t, d, sdk.EntityRole, guildID, roleA)
	if len(r.Permissions) != 1 || r.Permissions[0].Value != "8200" ||
		len(r.Permissions[0].Names) != 2 || r.Permissions[0].Names[0] != "ADMINISTRATOR" {
		t.Errorf("permissions = %+v", r.Permissions)
	}
	if f, ok := findFlags(r, "flags"); !ok || flagNames(f) != "IN_PROMPT" {
		t.Errorf("role flags = %+v", f)
	}
	if fact(r, "mention") != "<@&300000000000000001>" || fact(r, "color") != "#e74c3c" || fact(r, "managed_by") != "<@222222222222222222>" {
		t.Errorf("facts = %+v", r.Facts)
	}
	if !hasSnowflake(r, "tags.bot_id", otherID) {
		t.Errorf("snowflakes = %+v", r.Snowflakes)
	}
}

func TestInspectRoleAppearance(t *testing.T) {
	d := newFake()
	d.state.visibleGuild = guildID
	for _, tc := range []struct {
		palette, style, primary, secondary, tertiary string
	}{
		{`{"primary_color":0,"secondary_color":null,"tertiary_color":null}`, "Solid", "", "", ""},
		{`{"primary_color":1,"secondary_color":65280}`, "Gradient", "#000001", "#00ff00", ""},
		{`{"primary_color":11127295,"secondary_color":16759788,"tertiary_color":16761760}`, "Holographic", "#a9c9ff", "#ffbbec", "#ffc3a0"},
		{`{"primary_color":1,"secondary_color":16777216}`, "", "#000001", "", ""},
	} {
		data := `{"id":"300000000000000001","colors":` + tc.palette + `,"unicode_emoji":"\u2728"}`
		d.put(data, sdk.EntityRole, guildID, roleA)
		r := mustInspect(t, d, sdk.EntityRole, guildID, roleA)
		if fact(r, "role_style") != tc.style || fact(r, "color") != tc.primary || fact(r, "secondary_color") != tc.secondary ||
			fact(r, "tertiary_color") != tc.tertiary || fact(r, "unicode_emoji") != "\u2728" {
			t.Errorf("palette %s: %+v", tc.palette, r.Facts)
		}
	}
	d.put(`{"id":"300000000000000001","color":1,"colors":{"primary_color":1,"secondary_color":2},"icon":"portrait"}`, sdk.EntityRole, guildID, roleA)
	r := mustInspect(t, d, sdk.EntityRole, guildID, roleA)
	if fact(r, "icon_url") != "https://cdn.discordapp.com/role-icons/300000000000000001/portrait.png?size=4096" {
		t.Errorf("icon: %+v", r.Facts)
	}
	projected, err := d.inspector().Inspect(t.Context(), InspectArgs{Kind: r.Kind, IDs: r.IDs, ScalarFields: []string{"id", "color"}})
	if err != nil || fact(projected, "color") != "#000001" || fact(projected, "role_style") != "" ||
		fact(projected, "secondary_color") != "" || fact(projected, "icon_url") != "" {
		t.Fatalf("scoped role: %+v, %v", projected, err)
	}
}

func TestInspectIdentityBeforeProjection(t *testing.T) {
	for _, tc := range []struct {
		kind sdk.Entity
		ids  []snowflake.ID
		data string
	}{
		{sdk.EntityUser, []snowflake.ID{meID}, userJSON},
		{sdk.EntityGuild, []snowflake.ID{guildID}, `{"id":"200","name":"other"}`},
		{sdk.EntityMember, []snowflake.ID{guildID, otherID}, memberJSON},
		{sdk.EntityMember, []snowflake.ID{guildID, meID}, `{"user_id":"175928847299117063","user":{"id":"2"}}`},
		{sdk.EntityMember, []snowflake.ID{guildID, meID}, `{"user":{"id":"175928847299117063"},"guild_id":"200"}`},
		{sdk.EntityRole, []snowflake.ID{guildID, roleA}, `{"id":"2","permissions":"8"}`},
		{sdk.EntityRole, []snowflake.ID{guildID, roleA}, `{"id":"300000000000000001","guild_id":"200"}`},
	} {
		d := newFake()
		d.state.visibleGuild = guildID
		path, _ := restRoute(tc.kind, tc.ids)
		d.routes["GET "+path] = json.RawMessage(tc.data)
		args := InspectArgs{Kind: tc.kind, IDs: tc.ids, ScalarFields: []string{"name", "flags"}}
		if r, err := d.inspector().Inspect(t.Context(), args); err == nil || r != nil {
			t.Errorf("inspected wrong fetched %s: %+v", tc.kind, r)
		}
		d.put(tc.data, tc.kind, tc.ids...)
		args.ScalarFields = nil
		if r, err := d.inspector().Inspect(t.Context(), args); err == nil || r != nil {
			t.Errorf("inspected wrong cached %s: %+v", tc.kind, r)
		}
	}
}

func TestPermissionBreakdownRejectsAnotherMember(t *testing.T) {
	d := guildFake()
	d.put(memberJSON, sdk.EntityMember, guildID, snowflake.ID(3))
	b, err := d.inspector().Permissions(t.Context(), guildID, 0, 3)
	if err != nil || b.MemberCached || b.Value != "68608" {
		t.Fatalf("wrong member contributed its roles: %v, %v", b, err)
	}
}

func TestInspectUnavailableServer(t *testing.T) {
	d := guildFake()
	d.state.visibleGuild = 0
	insp := d.inspector()
	for _, args := range []InspectArgs{
		{Kind: sdk.EntityGuild, IDs: []snowflake.ID{guildID}},
		{Kind: sdk.EntityMember, IDs: []snowflake.ID{guildID, meID}},
		{Kind: sdk.EntityRole, IDs: []snowflake.ID{guildID, roleA}},
	} {
		if report, err := insp.Inspect(t.Context(), args); err == nil || report != nil {
			t.Errorf("inspected hidden %s: %v", args.Kind, report)
		}
	}
	if len(d.requests) != 0 {
		t.Fatalf("fetched hidden objects: %v", d.requests)
	}
}

func TestInspectEventFromGuildList(t *testing.T) {
	d := newFake()
	d.state.visibleGuild = guildID
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID, Type: 2}
	const path = "/guilds/197038439483310086/scheduled-events"
	const event = `{"id":"600000000000000004","guild_id":"197038439483310086","name":"Book club",
		"channel_id":"400000000000000002","creator_id":"222222222222222222","status":1,"entity_type":2,
		"scheduled_start_time":"2030-07-12T10:00:00+02:00","scheduled_end_time":null,"privacy_level":2}`
	d.routes["GET "+path+"?with_user_count=true"] = json.RawMessage(`[{"id":"5","name":"Another event"},` + event + `]`)
	r := mustInspect(t, d, sdk.EntityEvent, guildID, messageID)
	if r.Source != "rest" || r.Route != path || r.Primary == nil || r.Primary.ID != messageID ||
		!hasSnowflake(r, "creator_id", otherID) || !hiddenSet(r)["privacy_level"] || hiddenSet(r)["name"] ||
		fact(r, "scheduled_start_time") != "2030-07-12T08:00:00Z" || fact(r, "scheduled_end_time") != "" ||
		fact(r, "jump_link") != "https://discord.com/events/197038439483310086/600000000000000004" {
		t.Fatalf("event report = %+v", r)
	}
	d.state.visibleGuild = 0
	args := json.RawMessage(`{"kind":"event","ids":["197038439483310086","600000000000000004"]}`)
	if _, err := d.inspector().Call(t.Context(), MethodInspect, args); err == nil || len(d.requests) != 1 {
		t.Fatal("requested events from an inaccessible server")
	}
	d.state.visibleGuild = guildID
	d.put(event, sdk.EntityEvent, guildID, messageID)
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID, Type: 2, ViewDenied: true}
	if _, err := d.inspector().Call(t.Context(), MethodInspect, args); err == nil {
		t.Fatal("inspected an event after losing channel visibility")
	}
}

func TestInspectLiveStage(t *testing.T) {
	d := newFake()
	d.state.visibleGuild = guildID
	d.state.channels[channelID] = sdk.ChannelInfo{ID: channelID, GuildID: guildID, Type: 13, StageID: messageID}
	const stage = `{"id":"600000000000000004","channel_id":"400000000000000002","guild_id":"197038439483310086",
		"topic":"Town hall","privacy_level":2,"guild_scheduled_event_id":"222222222222222222","discoverable_disabled":false}`
	d.put(stage, sdk.EntityStage, channelID, messageID)
	r := mustInspect(t, d, sdk.EntityStage, channelID, messageID)
	hidden := hiddenSet(r)
	if r.Source != "cache" || r.Primary == nil || r.Primary.ID != messageID || fact(r, "created") == "" ||
		!hasSnowflake(r, "guild_scheduled_event_id", otherID) || !hidden["privacy_level"] || !hidden["discoverable_disabled"] || hidden["topic"] {
		t.Fatalf("stage report = %+v", r)
	}
	args := InspectArgs{Kind: r.Kind, IDs: r.IDs, ScalarFields: []string{"id", "privacy_level", "discoverable_disabled"}}
	insp := d.inspector()
	scoped, err := insp.Inspect(sdk.WithLogin(t.Context(), d.login), args)
	if err != nil || string(scoped.Raw) != `{"id":"600000000000000004","privacy_level":2,"discoverable_disabled":false}` ||
		len(scoped.Snowflakes) != 1 || hiddenSet(scoped)["guild_scheduled_event_id"] || fact(scoped, "created") != fact(r, "created") {
		t.Fatalf("scoped stage report = %+v, %v", scoped, err)
	}
	if report, err := insp.Inspect(sdk.WithLogin(t.Context(), sdk.Login{AccountID: otherID, Generation: d.login.Generation}), args); err == nil || report != nil {
		t.Fatal("returned a stage to a different account")
	}
}

func TestInspectStageRequiresCurrentRoom(t *testing.T) {
	d := newFake()
	d.state.visibleGuild = guildID
	room := sdk.ChannelInfo{ID: channelID, GuildID: guildID, Type: 13, StageID: messageID}
	d.state.channels[channelID] = room
	insp := d.inspector()
	args := InspectArgs{Kind: sdk.EntityStage, IDs: []snowflake.ID{channelID, messageID}}
	deny := func() {
		t.Helper()
		if report, err := insp.Inspect(t.Context(), args); err == nil || report != nil || len(d.requests) != 0 {
			t.Fatalf("stage report = %+v, requests = %v", report, d.requests)
		}
	}
	deny()
	for _, raw := range []string{
		`{"id":"7","channel_id":"400000000000000002","guild_id":"197038439483310086"}`,
		`{"id":"600000000000000004","channel_id":"8","guild_id":"197038439483310086"}`,
		`{"id":"600000000000000004","channel_id":"400000000000000002","guild_id":"9"}`,
	} {
		d.put(raw, args.Kind, args.IDs...)
		deny()
	}
	d.put(`{"id":"600000000000000004","channel_id":"400000000000000002","guild_id":"197038439483310086"}`, args.Kind, args.IDs...)
	for _, change := range []func(*sdk.ChannelInfo){
		func(c *sdk.ChannelInfo) { c.StageID = 0 },
		func(c *sdk.ChannelInfo) { c.StageID++ },
		func(c *sdk.ChannelInfo) { c.Type = 2 },
		func(c *sdk.ChannelInfo) { c.ViewDenied = true },
	} {
		current := room
		change(&current)
		d.state.channels[channelID] = current
		deny()
	}
	d.state.channels[channelID] = room
	d.state.visibleGuild = 0
	deny()
}

func TestInspectSound(t *testing.T) {
	d := newFake()
	const soundID snowflake.ID = 175928847299117063
	const sound = `{"guild_id":"197038439483310086","sound_id":"175928847299117063","name":"Chime","available":true,` +
		`"user_id":"222222222222222222","user":{"id":"222222222222222222","username":"Nova"},"volume":0.5}`
	d.put(sound, sdk.EntitySound, guildID, soundID)
	r := mustInspect(t, d, sdk.EntitySound, guildID, soundID)
	if r.Source != "cache" || string(r.Raw) != sound || r.Primary == nil || r.Primary.Path != "sound_id" ||
		r.Primary.ID != soundID || fact(r, "created") != "2016-04-30T11:18:25.796Z" || fact(r, "age") == "" {
		t.Fatalf("sound report = %+v", r)
	}
	if h := hiddenSet(r); !h["sound_id"] || !h["available"] || !h["user_id"] || h["user"] || h["volume"] || h["name"] {
		t.Errorf("hidden fields = %v", h)
	}
	if !hasSnowflake(r, "user.id", otherID) || !hasSnowflake(r, "guild_id", guildID) {
		t.Errorf("snowflakes = %+v", r.Snowflakes)
	}
	args := InspectArgs{Kind: r.Kind, IDs: r.IDs, ScalarFields: []string{"name"}}
	scoped, err := d.inspector().Inspect(t.Context(), args)
	if err != nil || scoped.Primary != nil || len(scoped.Facts) != 0 || len(scoped.Snowflakes) != 0 ||
		len(scoped.Hidden) != 0 || string(scoped.Raw) != `{"name":"Chime"}` {
		t.Fatalf("restricted sound report = %+v, %v", scoped, err)
	}
}

func TestInspectSoundRequiresExactCacheEntry(t *testing.T) {
	d := newFake()
	insp := d.inspector()
	args := InspectArgs{Kind: sdk.EntitySound, IDs: []snowflake.ID{guildID, 71}}
	for _, raw := range []string{
		"",
		`{"guild_id":"145","sound_id":"71"}`,
		`{"guild_id":"197038439483310086","sound_id":"72"}`,
		`{"guild_id":"197038439483310086","id":"71"}`,
	} {
		if raw != "" {
			d.put(raw, args.Kind, args.IDs...)
		}
		if r, err := insp.Inspect(t.Context(), args); err == nil || r != nil || len(d.requests) != 0 {
			t.Fatalf("sound %q: report=%+v requests=%v", raw, r, d.requests)
		}
	}
}

func TestInspectExpressionOwner(t *testing.T) {
	for _, kind := range []sdk.Entity{sdk.EntityEmoji, sdk.EntitySticker} {
		t.Run(string(kind), func(t *testing.T) {
			d := guildFake()
			d.state.assetOwner = guildID
			ids := []snowflake.ID{7, guildID}
			insp := d.inspector()
			reject := func(args InspectArgs) {
				t.Helper()
				if r, err := insp.Inspect(t.Context(), args); err == nil || r != nil {
					t.Fatalf("accepted inconsistent asset %+v: %+v", args, r)
				}
			}
			d.put(`{"id":"7","name":"wave"}`, kind, ids...)
			for _, keys := range [][]snowflake.ID{ids, ids[:1]} {
				r := mustInspect(t, d, kind, keys...)
				if r.Source != "cache" || r.Primary == nil || r.Primary.ID != 7 {
					t.Fatalf("wrong cached asset: %+v", r)
				}
			}
			reject(InspectArgs{Kind: kind, IDs: ids, ExpressionGuild: 200})
			reject(InspectArgs{Kind: kind, IDs: []snowflake.ID{7, 0}})
			d.state.visibleGuild = 200
			reject(InspectArgs{Kind: kind, IDs: []snowflake.ID{7, 200}})
			reject(InspectArgs{Kind: kind, IDs: ids[:1]})
			d.state.visibleGuild = guildID
			for _, data := range []string{`{"id":"8"}`, `{"id":"7","guild_id":"200"}`, `{"id":"7","guild_id":{}}`} {
				d.put(data, kind, ids...)
				reject(InspectArgs{Kind: kind, IDs: ids[:1]})
				reject(InspectArgs{Kind: kind, IDs: ids, ScalarFields: []string{"name"}})
			}
			d.state.assetOwner = 0
			reject(InspectArgs{Kind: kind, IDs: ids[:1], ExpressionGuild: guildID})
			reject(InspectArgs{Kind: kind, IDs: []snowflake.ID{7, 200}})
			if len(d.requests) != 0 {
				t.Fatalf("used REST for an inaccessible or scoped expression: %v", d.requests)
			}
			path := "/guilds/" + guildID.String() + "/" + string(kind) + "s/7"
			d.routes["GET "+path] = json.RawMessage(`{"id":"7","name":"wave"}`)
			if r := mustInspect(t, d, kind, ids...); r.Route != path || r.Primary == nil || r.Primary.ID != 7 {
				t.Fatalf("wrong fetched expression: %+v", r)
			}
			for _, data := range []string{`{"id":"8"}`, `{"id":"7","guild_id":"200"}`} {
				d.routes["GET "+path] = json.RawMessage(data)
				reject(InspectArgs{Kind: kind, IDs: ids})
			}
		})
	}
}

func TestInspectUnscopedExpressionRoutes(t *testing.T) {
	d := newFake()
	for _, body := range []string{`{"type":"GUILD","guild":{"id":"100"}}`, `{"type":"APPLICATION","application":{"id":"200"}}`} {
		d.routes["GET /emojis/7/source"] = json.RawMessage(body)
		r := mustInspect(t, d, sdk.EntityEmoji, 7)
		if r.Route != "/emojis/7/source" || r.Primary != nil || string(r.Raw) != body {
			t.Fatalf("misidentified emoji source as its own asset: %+v", r)
		}
	}
	d.routes["GET /stickers/7"] = json.RawMessage(`{"id":"7","type":1,"format_type":3}`)
	if r := mustInspect(t, d, sdk.EntitySticker, 7); r.Primary == nil || r.Primary.ID != 7 || fact(r, "url") != appBase+"/stickers/7.json" {
		t.Fatalf("wrong pack sticker: %+v", r)
	}
	for _, kind := range []sdk.Entity{sdk.EntityEmoji, sdk.EntitySticker} {
		ids := []snowflake.ID{7}
		path, _ := restRoute(kind, ids)
		d.routes["GET "+path] = json.RawMessage(`{"id":"8"}`)
		if r, err := d.inspector().Inspect(t.Context(), InspectArgs{Kind: kind, IDs: ids}); err == nil || r != nil {
			t.Fatalf("accepted unrelated %s: %+v", kind, r)
		}
	}
}

func TestInspectRejectsBadArgs(t *testing.T) {
	insp := newFake().inspector()
	if _, err := insp.Call(t.Context(), MethodInspect, json.RawMessage(`{"kind":"message","ids":["1"]}`)); err == nil {
		t.Error("message with one id succeeded")
	}
	if _, err := insp.Call(t.Context(), MethodInspect, json.RawMessage(`{"kind":"planet","ids":["1"]}`)); err == nil {
		t.Error("unknown kind succeeded")
	}
	if _, err := insp.Call(t.Context(), MethodInspect, json.RawMessage(`{"kind":"user","ids":["222222222222222222"]}`)); err == nil {
		t.Error("uncached user with failing fetch succeeded")
	}
}

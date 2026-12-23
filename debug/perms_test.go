package debug

import (
	"strings"
	"testing"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/discord"
	"github.com/Wailscord/app/sdk/snowflake"
)

const (
	guildJSON = `{"id":"197038439483310086","name":"Test","owner_id":"222222222222222222","mfa_level":0,
		"system_channel_flags":9,"nsfw_level":0,"features":["COMMUNITY"],
		"roles":[{"id":"197038439483310086","name":"@everyone","permissions":"68608","position":0,"flags":0},
		{"id":"300000000000000001","name":"Mods","permissions":"8192","position":1,"flags":1}]}`
	memberJSON = `{"user":{"id":"175928847299117063","username":"me"},"roles":["300000000000000001"],
		"joined_at":"2020-01-01T00:00:00Z","flags":2,"pending":false,"deaf":false}`
	channelJSON = `{"id":"400000000000000002","guild_id":"197038439483310086","type":0,"name":"general","flags":2,
		"last_message_id":"600000000000000004","permission_overwrites":[
		{"id":"197038439483310086","type":0,"allow":"0","deny":"2048"},
		{"id":"300000000000000001","type":0,"allow":"2048","deny":"0"},
		{"id":"175928847299117063","type":1,"allow":"0","deny":"65536"}]}`
)

func guildFake() *fakeDiscord {
	d := newFake()
	d.state.visibleGuild = guildID
	d.put(guildJSON, sdk.EntityGuild, guildID)
	d.put(memberJSON, sdk.EntityMember, guildID, meID)
	d.put(channelJSON, sdk.EntityChannel, channelID)
	return d
}

func TestPermissionBreakdownChannel(t *testing.T) {
	d := guildFake()
	d.state.perms[channelID] = uint64(discord.PermViewChannel | discord.PermSendMessages | discord.PermManageMessages)
	b, err := d.inspector().Permissions(t.Context(), 0, channelID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(b.Names, ","); got != "VIEW_CHANNEL,SEND_MESSAGES,MANAGE_MESSAGES" {
		t.Errorf("names = %s", got)
	}
	var kinds []string
	for _, s := range b.Steps {
		kinds = append(kinds, s.Kind)
	}
	if got := strings.Join(kinds, ","); got != "everyone,role,overwrite_everyone,overwrite_roles,overwrite_member" {
		t.Errorf("steps = %s", got)
	}
	decided := map[string]string{}
	for _, r := range b.Rows {
		decided[r.Name] = r.DecidedBy
	}
	if decided["SEND_MESSAGES"] != "#general role overwrites" || decided["READ_MESSAGE_HISTORY"] != "#general member overwrite" {
		t.Errorf("decidedBy = %q, %q", decided["SEND_MESSAGES"], decided["READ_MESSAGE_HISTORY"])
	}
	if b.GuildID != guildID || !b.CurrentUser || b.CachedMatches == nil || !*b.CachedMatches {
		t.Errorf("breakdown = %+v", b)
	}
	if len(d.requests) != 0 {
		t.Errorf("cached objects caused requests %v", d.requests)
	}
}

func TestPermissionBreakdownRequiresSameServer(t *testing.T) {
	d := guildFake()
	insp := d.inspector()
	reject := func(guild, channel snowflake.ID) {
		t.Helper()
		if b, err := insp.Permissions(t.Context(), guild, channel, 0); err == nil {
			t.Fatalf("computed permissions for unrelated resources: %+v", b)
		}
	}
	d.put(`{"id":"500000000000000003","guild_id":"197038439483310086","type":11,"parent_id":"400000000000000002"}`, sdk.EntityChannel, threadID)
	if b, err := insp.Permissions(t.Context(), guildID, threadID, 0); err != nil || b.GuildID != guildID || b.ParentID != channelID {
		t.Fatalf("valid thread: %+v, %v", b, err)
	}
	for _, parent := range []string{
		`{"id":"400000000000000002","guild_id":"200","type":0}`,
		`{"id":"400000000000000002","guild_id":"197038439483310086","type":11}`,
		`{"id":"400000000000000002","type":1}`,
	} {
		d.put(parent, sdk.EntityChannel, channelID)
		reject(guildID, threadID)
	}
	d.put(`{"id":"400000000000000002","guild_id":"200","type":0}`, sdk.EntityChannel, channelID)
	reject(guildID, channelID)
	d.put(`{"id":"500000000000000003","guild_id":"197038439483310086","type":11}`, sdk.EntityChannel, threadID)
	reject(guildID, threadID)
	if len(d.requests) != 0 {
		t.Fatalf("invalid parent caused requests %v", d.requests)
	}
}

func baseInput() permInput {
	return permInput{
		GuildID: guildID, UserID: meID, MeID: meID, OwnerID: otherID, Now: testNow,
		Everyone: &roleInfo{ID: guildID, Name: "@everyone", Permissions: discord.PermViewChannel | discord.PermSendMessages | discord.PermReadMessageHistory},
		Member:   &memberInfo{Roles: []snowflake.ID{roleA}},
	}
}

func TestComputeBreakdown(t *testing.T) {
	future := testNow.Add(time.Hour)
	tests := []struct {
		name   string
		mutate func(*permInput)
		want   discord.Permissions
	}{
		{"everyone only", func(*permInput) {}, discord.PermViewChannel | discord.PermSendMessages | discord.PermReadMessageHistory},
		{"administrator role", func(in *permInput) {
			in.Roles = []roleInfo{{ID: roleA, Name: "Admin", Permissions: discord.PermAdministrator}}
			in.Channel = &channelPerms{Overwrites: []overwrite{{ID: guildID, Deny: discord.PermViewChannel}}}
		}, discord.PermAll},
		{"owner", func(in *permInput) { in.OwnerID = meID }, discord.PermAll},
		{"owner without required 2FA", func(in *permInput) { in.OwnerID, in.MFALevel = meID, 1 }, discord.PermAll &^ discord.PermElevated},
		{"timed out", func(in *permInput) { in.Member.TimeoutUntil = &future }, discord.PermViewChannel | discord.PermReadMessageHistory},
		{"timeout expired", func(in *permInput) { past := testNow.Add(-time.Hour); in.Member.TimeoutUntil = &past },
			discord.PermViewChannel | discord.PermSendMessages | discord.PermReadMessageHistory},
		{"quarantined", func(in *permInput) { in.Member.Flags = 1 << 8 }, discord.PermViewChannel | discord.PermReadMessageHistory},
		{"everyone role missing", func(in *permInput) { in.Everyone = nil }, defaultEveryone},
		{"locked thread", func(in *permInput) {
			in.Everyone.Permissions |= discord.PermSendMessagesInThreads
			in.Channel = &channelPerms{ID: channelID}
			in.Thread = &channelPerms{ID: threadID, ParentID: channelID, Type: discord.ChannelPublicThread, Locked: true}
		}, discord.PermViewChannel | discord.PermReadMessageHistory | discord.PermSendMessagesInThreads},
		{"private thread not joined", func(in *permInput) {
			in.Channel = &channelPerms{ID: channelID}
			in.Thread = &channelPerms{ID: threadID, ParentID: channelID, Type: discord.ChannelPrivateThread}
		}, 0},
		{"scheduled for deletion", func(in *permInput) {
			in.Channel = &channelPerms{ID: channelID, Flags: channelFlagScheduled}
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := baseInput()
			tt.mutate(&in)
			b := computeBreakdown(in)
			if b.Value != tt.want.String() {
				t.Errorf("value = %s %v; want %v", b.Value, b.Names, permissionNames(tt.want))
			}
		})
	}
}

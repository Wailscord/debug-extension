package debug

import (
	"encoding/json"
	"math/bits"
	"strconv"
	"strings"
	"time"

	"github.com/Wailscord/app/sdk/discord"
	"github.com/Wailscord/app/sdk/snowflake"
)

var permissionTable = newPermissionTable()

func newPermissionTable() FlagTable {
	table := FlagTable{Name: TablePermissions}
	for _, p := range discord.PermissionNames {
		table.Defs = append(table.Defs, client(uint8(bits.TrailingZeros64(uint64(p.Bit))), p.Name))
	}
	return table
}

const defaultEveryone = discord.PermCreateInstantInvite | discord.PermChangeNickname | discord.PermViewChannel | discord.PermSendMessages |
	discord.PermEmbedLinks | discord.PermAttachFiles | discord.PermReadMessageHistory | discord.PermMentionEveryone | discord.PermUseExternalEmojis |
	discord.PermUseExternalStickers | discord.PermAddReactions | discord.PermCreatePublicThreads | discord.PermCreatePrivateThreads |
	discord.PermSendMessagesInThreads | discord.PermSendPolls | discord.PermConnect | discord.PermSpeak | discord.PermUseVAD | discord.PermStream |
	discord.PermUseEmbeddedActivities | discord.PermUseSoundboard | discord.PermRequestToSpeak | discord.PermUseApplicationCommands |
	discord.PermCreateGuildExpressions | discord.PermCreateEvents | discord.PermUseExternalApps

const (
	memberFlagIsGuest     uint64 = 1 << 4
	memberFlagsQuarantine uint64 = 1<<7 | 1<<8 | 1<<10
	channelFlagScheduled  uint64 = 1 << 9
)

type PermissionField struct {
	Path  string   `json:"path"`
	Value string   `json:"value"`
	Names []string `json:"names"`
}

type PermStep struct {
	Kind    string       `json:"kind"`
	Label   string       `json:"label"`
	ID      snowflake.ID `json:"id,omitzero"`
	Allow   string       `json:"allow,omitempty"`
	Deny    string       `json:"deny,omitempty"`
	Granted []string     `json:"granted"`
	Removed []string     `json:"removed"`
	Result  string       `json:"result"`
}

type PermRow struct {
	Bit       uint8  `json:"bit"`
	Name      string `json:"name"`
	Allowed   bool   `json:"allowed"`
	DecidedBy string `json:"decidedBy,omitempty"`
}

type Breakdown struct {
	GuildID       snowflake.ID `json:"guildId"`
	ChannelID     snowflake.ID `json:"channelId,omitzero"`
	ParentID      snowflake.ID `json:"parentId,omitzero"`
	UserID        snowflake.ID `json:"userId"`
	CurrentUser   bool         `json:"currentUser"`
	Owner         bool         `json:"owner"`
	Administrator bool         `json:"administrator"`
	TimedOut      bool         `json:"timedOut"`
	TimeoutUntil  *time.Time   `json:"timeoutUntil,omitempty"`
	Quarantined   bool         `json:"quarantined"`
	Pending       bool         `json:"pending"`
	Guest         bool         `json:"guest"`
	MFARequired   bool         `json:"mfaRequired"`
	MemberCached  bool         `json:"memberCached"`
	MissingRoles  []string     `json:"missingRoles,omitempty"`
	Notes         []string     `json:"notes,omitempty"`
	Steps         []PermStep   `json:"steps"`
	Value         string       `json:"value"`
	Names         []string     `json:"names"`
	Rows          []PermRow    `json:"rows"`
	Cached        string       `json:"cached,omitempty"`
	CachedMatches *bool        `json:"cachedMatches,omitempty"`
}

type roleInfo struct {
	ID          snowflake.ID
	Name        string
	Permissions discord.Permissions
}

type overwrite struct {
	ID    snowflake.ID
	Type  int
	Allow discord.Permissions
	Deny  discord.Permissions
}

type memberInfo struct {
	Roles        []snowflake.ID
	TimeoutUntil *time.Time
	Flags        uint64
	Pending      bool
}

type channelPerms struct {
	ID         snowflake.ID
	ParentID   snowflake.ID
	Type       int
	Name       string
	Flags      uint64
	Overwrites []overwrite
	Locked     bool
	Joined     bool
}

type permInput struct {
	GuildID      snowflake.ID
	UserID       snowflake.ID
	MeID         snowflake.ID
	OwnerID      snowflake.ID
	MFALevel     int
	MeHasMFA     bool
	Everyone     *roleInfo
	Roles        []roleInfo
	MissingRoles []snowflake.ID
	Member       *memberInfo
	Channel      *channelPerms
	Thread       *channelPerms
	Now          time.Time
}

type permTracker struct {
	value   discord.Permissions
	steps   []PermStep
	decided [64]string
}

func (t *permTracker) set(kind, label string, id snowflake.ID, next discord.Permissions) *PermStep {
	before := t.value
	t.value = next
	for bit := range 64 {
		if (before^next)&(1<<bit) != 0 {
			t.decided[bit] = label
		}
	}
	t.steps = append(t.steps, PermStep{
		Kind: kind, Label: label, ID: id,
		Granted: permissionNames(next &^ before),
		Removed: permissionNames(before &^ next),
		Result:  next.String(),
	})
	return &t.steps[len(t.steps)-1]
}

func computeBreakdown(in permInput) Breakdown {
	b := Breakdown{GuildID: in.GuildID, UserID: in.UserID, CurrentUser: in.UserID == in.MeID && in.MeID != 0}
	for _, id := range in.MissingRoles {
		b.MissingRoles = append(b.MissingRoles, id.String())
	}
	b.MemberCached = in.Member != nil
	b.Owner = in.OwnerID != 0 && in.OwnerID == in.UserID
	b.MFARequired = in.MFALevel == 1 && b.CurrentUser && !in.MeHasMFA
	if in.Member != nil {
		b.TimedOut = in.Member.TimeoutUntil != nil && in.Member.TimeoutUntil.After(in.Now)
		if b.TimedOut {
			b.TimeoutUntil = in.Member.TimeoutUntil
		}
		b.Quarantined = in.Member.Flags&memberFlagsQuarantine != 0
		b.Pending = in.Member.Pending
		b.Guest = in.Member.Flags&memberFlagIsGuest != 0
	}
	ch := in.Channel
	if in.Thread != nil {
		b.ChannelID, b.ParentID = in.Thread.ID, in.Thread.ParentID
	} else if ch != nil {
		b.ChannelID = ch.ID
	}

	var t permTracker
	switch {
	case scheduledForDeletion(in.Thread) || scheduledForDeletion(ch):
		t.set("deleted", "Channel is scheduled for deletion", 0, 0)
	case b.Owner:
		t.set("owner", "Server owner", in.OwnerID, discord.PermAll)
		stripMFA(&t, b.MFARequired)
	default:
		b.Administrator = computeMember(&t, in, &b)
		stripMFA(&t, b.MFARequired)
	}
	if in.Thread != nil && !scheduledForDeletion(in.Thread) && !scheduledForDeletion(ch) {
		applyThread(&t, in.Thread, b.Guest)
	}
	b.Steps = t.steps
	b.Value = t.value.String()
	b.Names = permissionNames(t.value)
	for _, d := range permissionTable.Defs {
		b.Rows = append(b.Rows, PermRow{
			Bit: d.Bit, Name: d.Name,
			Allowed:   t.value&(1<<d.Bit) != 0,
			DecidedBy: t.decided[d.Bit],
		})
	}
	return b
}

func scheduledForDeletion(c *channelPerms) bool {
	return c != nil && c.Flags&channelFlagScheduled != 0
}

func computeMember(t *permTracker, in permInput, b *Breakdown) bool {
	if in.Everyone != nil {
		t.set("everyone", "@everyone", in.Everyone.ID, in.Everyone.Permissions)
	} else {
		t.set("everyone", "@everyone (default, role not cached)", in.GuildID, defaultEveryone)
	}
	for _, r := range in.Roles {
		t.set("role", r.Name, r.ID, t.value|r.Permissions)
	}
	admin := t.value&discord.PermAdministrator != 0
	if admin {
		t.set("administrator", "Administrator grants every permission", 0, discord.PermAll)
	} else {
		if in.Channel != nil {
			applyOverwrites(t, in)
		}
		if in.Member != nil && t.value&discord.PermAdministrator == 0 {
			if b.Quarantined {
				t.set("quarantine", "AutoMod quarantine", 0, t.value&discord.PermQuarantineMask)
			}
			if b.TimedOut {
				t.set("timeout", "Timed out", 0, t.value&discord.PermTimeoutMask)
			}
		}
	}
	if b.Pending {
		t.set("pending", "Membership screening pending", 0, t.value&discord.PermLurkerMask)
	}
	if b.Guest {
		t.set("guest", "Guest member", 0, t.value&discord.PermGuestMask)
	}
	return admin
}

func applyOverwrites(t *permTracker, in permInput) {
	ch := in.Channel
	byID := make(map[snowflake.ID]overwrite, len(ch.Overwrites))
	for _, o := range ch.Overwrites {
		byID[o.ID] = o
	}
	if o, ok := byID[in.GuildID]; ok {
		s := t.set("overwrite_everyone", "#"+ch.Name+" @everyone overwrite", o.ID, (t.value&^o.Deny)|o.Allow)
		s.Allow, s.Deny = o.Allow.String(), o.Deny.String()
	}
	if in.Member == nil {
		return
	}
	var allow, deny discord.Permissions
	matched := false
	for _, id := range in.Member.Roles {
		if o, ok := byID[id]; ok {
			allow |= o.Allow
			deny |= o.Deny
			matched = true
		}
	}
	if matched {
		s := t.set("overwrite_roles", "#"+ch.Name+" role overwrites", 0, (t.value&^deny)|allow)
		s.Allow, s.Deny = allow.String(), deny.String()
	}
	if o, ok := byID[in.UserID]; ok {
		s := t.set("overwrite_member", "#"+ch.Name+" member overwrite", o.ID, (t.value&^o.Deny)|o.Allow)
		s.Allow, s.Deny = o.Allow.String(), o.Deny.String()
	}
}

func stripMFA(t *permTracker, required bool) {
	if required && t.value&discord.PermElevated != 0 {
		t.set("mfa", "Server requires 2FA for moderation", 0, t.value&^discord.PermElevated)
	}
}

func applyThread(t *permTracker, th *channelPerms, guest bool) {
	switch {
	case th.Type == discord.ChannelMediaThread:
		t.set("thread", "Media thread", th.ID, discord.PermViewChannel|discord.PermReadMessageHistory)
	case th.Type == discord.ChannelPrivateThread && !th.Joined && !guest && t.value&discord.PermManageThreads == 0:
		t.set("thread", "Private thread not joined", th.ID, 0)
	case t.value&discord.PermSendMessagesInThreads == 0:
		t.set("thread", "Thread without SEND_MESSAGES_IN_THREADS", th.ID, t.value&^discord.PermSendMessages)
	case th.Locked && t.value&discord.PermManageThreads == 0:
		t.set("thread", "Locked thread", th.ID, t.value&^discord.PermSendMessages)
	default:
		t.set("thread", "Thread inherits SEND_MESSAGES_IN_THREADS", th.ID, t.value|discord.PermSendMessages)
	}
}

func permissionNames(p discord.Permissions) []string {
	names := []string{}
	for _, known := range discord.PermissionNames {
		if p.Has(known.Bit) {
			names = append(names, known.Name)
		}
	}
	return names
}

func parsePermissions(n *node) discord.Permissions {
	v, _ := parseBits(json.RawMessage(n.scalar()))
	return discord.Permissions(v)
}

func formatBits(v uint64) string { return strconv.FormatUint(v, 10) }

func parseBits(raw json.RawMessage) (uint64, bool) {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "null" {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		f, ferr := strconv.ParseFloat(s, 64)
		if ferr != nil || f < 0 {
			return 0, false
		}
		return uint64(f), true
	}
	return v, true
}

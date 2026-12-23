package debug

import (
	"fmt"
	"math/bits"
	"slices"
	"strconv"
)

type FlagDef struct {
	Bit    uint8
	Name   string
	Label  string
	Source string
}

type FlagTable struct {
	Name string
	Defs []FlagDef
}

type Flag struct {
	Bit    uint8  `json:"bit"`
	Value  string `json:"value"`
	Name   string `json:"name"`
	Label  string `json:"label,omitempty"`
	Source string `json:"source,omitempty"`
}

type FlagField struct {
	Path    string `json:"path,omitempty"`
	Table   string `json:"table"`
	Value   string `json:"value"`
	Flags   []Flag `json:"flags"`
	Unknown string `json:"unknown,omitempty"`
}

const (
	TableUser          = "user"
	TableMessage       = "message"
	TableChannel       = "channel"
	TableMember        = "member"
	TableRole          = "role"
	TableAttachment    = "attachment"
	TableSystemChannel = "system_channel"
	TableApplication   = "application"
	TablePermissions   = "permissions"
)

func client(bit uint8, name string) FlagDef { return FlagDef{Bit: bit, Name: name, Source: "client"} }

func badge(bit uint8, name, label string) FlagDef {
	return FlagDef{Bit: bit, Name: name, Label: label, Source: "client"}
}

func docs(bit uint8, name string) FlagDef { return FlagDef{Bit: bit, Name: name, Source: "docs"} }

var userFlags = FlagTable{Name: TableUser, Defs: []FlagDef{
	badge(0, "STAFF", "Discord Staff"),
	badge(1, "PARTNER", "Partnered Server Owner"),
	badge(2, "HYPESQUAD", "HypeSquad Events"),
	badge(3, "BUG_HUNTER_LEVEL_1", "Discord Bug Hunter"),
	client(4, "MFA_SMS"),
	client(5, "PREMIUM_PROMO_DISMISSED"),
	badge(6, "HYPESQUAD_ONLINE_HOUSE_1", "HypeSquad Bravery"),
	badge(7, "HYPESQUAD_ONLINE_HOUSE_2", "HypeSquad Brilliance"),
	badge(8, "HYPESQUAD_ONLINE_HOUSE_3", "HypeSquad Balance"),
	badge(9, "PREMIUM_EARLY_SUPPORTER", "Early Supporter"),
	docs(10, "TEAM_PSEUDO_USER"),
	docs(11, "IS_HUBSPOT_CONTACT"),
	docs(12, "SYSTEM"),
	client(13, "HAS_UNREAD_URGENT_MESSAGES"),
	badge(14, "BUG_HUNTER_LEVEL_2", "Discord Bug Hunter"),
	docs(15, "UNDERAGE_DELETED"),
	badge(16, "VERIFIED_BOT", "Verified App"),
	badge(17, "VERIFIED_DEVELOPER", "Early Verified Bot Developer"),
	badge(18, "CERTIFIED_MODERATOR", "Moderator Programs Alumni"),
	client(19, "BOT_HTTP_INTERACTIONS"),
	client(20, "SPAMMER"),
	client(21, "DISABLE_PREMIUM"),
	{Bit: 22, Name: "ACTIVE_DEVELOPER", Label: "Active Developer", Source: "docs"},
	client(23, "PROVISIONAL_ACCOUNT"),
	docs(33, "HIGH_GLOBAL_RATE_LIMIT"),
	docs(34, "DELETED"),
	docs(35, "DISABLED_SUSPICIOUS_ACTIVITY"),
	docs(36, "SELF_DELETED"),
	docs(37, "PREMIUM_DISCRIMINATOR"),
	docs(38, "USED_DESKTOP_CLIENT"),
	docs(39, "USED_WEB_CLIENT"),
	docs(40, "USED_MOBILE_CLIENT"),
	docs(41, "DISABLED"),
	docs(43, "HAS_SESSION_STARTED"),
	client(44, "QUARANTINED"),
	docs(47, "PREMIUM_ELIGIBLE_FOR_UNIQUE_USERNAME"),
	client(50, "COLLABORATOR"),
	client(51, "RESTRICTED_COLLABORATOR"),
}}

var messageFlags = FlagTable{Name: TableMessage, Defs: []FlagDef{
	client(0, "CROSSPOSTED"),
	client(1, "IS_CROSSPOST"),
	client(2, "SUPPRESS_EMBEDS"),
	client(3, "SOURCE_MESSAGE_DELETED"),
	client(4, "URGENT"),
	client(5, "HAS_THREAD"),
	client(6, "EPHEMERAL"),
	client(7, "LOADING"),
	client(8, "FAILED_TO_MENTION_SOME_ROLES_IN_THREAD"),
	client(9, "GUILD_FEED_HIDDEN"),
	client(10, "SHOULD_SHOW_LINK_NOT_DISCORD_WARNING"),
	client(12, "SUPPRESS_NOTIFICATIONS"),
	client(13, "IS_VOICE_MESSAGE"),
	client(14, "HAS_SNAPSHOT"),
	client(15, "IS_COMPONENTS_V2"),
	client(16, "SENT_BY_SOCIAL_LAYER_INTEGRATION"),
	client(17, "HIDDEN_SUSPENDED_USER"),
	client(18, "IS_FIRST_BOOSTER"),
	client(19, "IS_GUILD_OFFICIAL"),
	client(21, "DISCORD_MANAGED"),
}}

var channelFlags = FlagTable{Name: TableChannel, Defs: []FlagDef{
	client(0, "GUILD_FEED_REMOVED"),
	client(1, "PINNED"),
	client(2, "ACTIVE_CHANNELS_REMOVED"),
	client(4, "REQUIRE_TAG"),
	client(5, "IS_SPAM"),
	client(7, "IS_GUILD_RESOURCE_CHANNEL"),
	client(8, "CLYDE_AI"),
	client(9, "IS_SCHEDULED_FOR_DELETION"),
	client(10, "IS_MEDIA_CHANNEL"),
	client(11, "SUMMARIES_DISABLED"),
	client(13, "IS_ROLE_SUBSCRIPTION_TEMPLATE_PREVIEW_CHANNEL"),
	client(14, "IS_BROADCASTING"),
	client(15, "HIDE_MEDIA_DOWNLOAD_OPTIONS"),
	client(16, "IS_JOIN_REQUEST_INTERVIEW_CHANNEL"),
	client(17, "OBFUSCATED"),
	client(19, "IS_MODERATOR_REPORT_CHANNEL"),
	client(21, "IS_SPOILER_CHANNEL"),
	client(22, "IS_GAME_INVITES_CHANNEL"),
	client(23, "HAS_ONLY_SYSTEM_MESSAGES"),
	client(26, "UNLISTED"),
}}

var memberFlags = FlagTable{Name: TableMember, Defs: []FlagDef{
	client(0, "DID_REJOIN"),
	client(1, "COMPLETED_ONBOARDING"),
	client(2, "BYPASSES_VERIFICATION"),
	client(3, "STARTED_ONBOARDING"),
	client(4, "IS_GUEST"),
	client(5, "STARTED_HOME_ACTIONS"),
	client(6, "COMPLETED_HOME_ACTIONS"),
	client(7, "AUTOMOD_QUARANTINED_USERNAME_OR_GUILD_NICKNAME"),
	client(8, "AUTOMOD_QUARANTINED_BIO"),
	client(9, "DM_SETTINGS_UPSELL_ACKNOWLEDGED"),
	client(10, "AUTOMOD_QUARANTINED_SERVER_TAG"),
}}

var roleFlags = FlagTable{Name: TableRole, Defs: []FlagDef{
	client(0, "IN_PROMPT"),
}}

var attachmentFlags = FlagTable{Name: TableAttachment, Defs: []FlagDef{
	client(0, "IS_CLIP"),
	client(1, "IS_THUMBNAIL"),
	client(2, "IS_REMIX"),
	client(3, "IS_SPOILER"),
	client(4, "CONTAINS_EXPLICIT_MEDIA"),
	client(5, "IS_ANIMATED"),
	client(6, "CONTAINS_GORE_CONTENT"),
	client(7, "CONTAINS_SELF_HARM_CONTENT"),
	client(8, "HAS_TIMELINE_COMMENTS"),
}}

var systemChannelFlags = FlagTable{Name: TableSystemChannel, Defs: []FlagDef{
	client(0, "SUPPRESS_JOIN_NOTIFICATIONS"),
	client(1, "SUPPRESS_PREMIUM_SUBSCRIPTIONS"),
	client(2, "SUPPRESS_GUILD_REMINDER_NOTIFICATIONS"),
	client(3, "SUPPRESS_JOIN_NOTIFICATION_REPLIES"),
	client(4, "SUPPRESS_ROLE_SUBSCRIPTION_PURCHASE_NOTIFICATIONS"),
	client(5, "SUPPRESS_ROLE_SUBSCRIPTION_PURCHASE_NOTIFICATION_REPLIES"),
	client(7, "SUPPRESS_CHANNEL_PROMPT_DEADCHAT"),
	client(9, "SUPPRESS_VOICE_SESSION_NOTIFICATIONS"),
	client(10, "SUPPRESS_GAMING_LEADERBOARD_NOTIFICATIONS"),
	client(11, "SUPPRESS_GUILD_SPACE_WHITEBOARD_NOTIFICATIONS"),
	client(12, "SUPPRESS_GUILD_SPACE_MUSIC_NOTIFICATIONS"),
}}

var applicationFlags = FlagTable{Name: TableApplication, Defs: []FlagDef{
	client(1, "EMBEDDED_RELEASED"),
	docs(2, "MANAGED_EMOJI"),
	client(3, "EMBEDDED_IAP"),
	docs(4, "GROUP_DM_CREATE"),
	docs(5, "RPC_PRIVATE_BETA"),
	client(6, "APPLICATION_AUTO_MODERATION_RULE_CREATE_BADGE"),
	client(7, "GAME_DISABLED"),
	docs(8, "PUBLIC_OAUTH2_CLIENT"),
	client(9, "CONTEXTLESS_ACTIVITY"),
	client(10, "SOCIAL_LAYER_INTEGRATION_LIMITED"),
	client(11, "CLOUD_GAMING_DEMO"),
	client(12, "GATEWAY_PRESENCE"),
	client(13, "GATEWAY_PRESENCE_LIMITED"),
	client(14, "GATEWAY_GUILD_MEMBERS"),
	client(15, "GATEWAY_GUILD_MEMBERS_LIMITED"),
	docs(16, "VERIFICATION_PENDING_GUILD_LIMIT"),
	docs(17, "EMBEDDED"),
	client(18, "GATEWAY_MESSAGE_CONTENT"),
	client(19, "GATEWAY_MESSAGE_CONTENT_LIMITED"),
	client(20, "EMBEDDED_FIRST_PARTY"),
	docs(21, "APPLICATION_COMMAND_MIGRATED"),
	client(23, "APPLICATION_COMMAND_BADGE"),
	docs(24, "ACTIVE"),
	docs(25, "ACTIVE_GRACE_PERIOD"),
	docs(26, "IFRAME_MODAL"),
	client(27, "SOCIAL_LAYER_INTEGRATION"),
	client(29, "PROMOTED"),
	client(30, "PARTNER"),
	client(33, "PARENT"),
	client(34, "DISABLE_RELATIONSHIPS_ACCESS"),
	docs(35, "STOREFRONT_ELIGIBLE"),
	client(38, "QUEST"),
	client(42, "DM_OPENS_ACTIVITY"),
}}

var flagTables = map[string]*FlagTable{
	TableUser:          &userFlags,
	TableMessage:       &messageFlags,
	TableChannel:       &channelFlags,
	TableMember:        &memberFlags,
	TableRole:          &roleFlags,
	TableAttachment:    &attachmentFlags,
	TableSystemChannel: &systemChannelFlags,
	TableApplication:   &applicationFlags,
	TablePermissions:   &permissionTable,
}

func DecodeFlags(table string, value uint64) (FlagField, error) {
	t, ok := flagTables[table]
	if !ok {
		return FlagField{}, fmt.Errorf("unknown flag table %q", table)
	}
	return t.decode(value), nil
}

func (t *FlagTable) decode(value uint64) FlagField {
	f := FlagField{Table: t.Name, Value: strconv.FormatUint(value, 10), Flags: []Flag{}}
	rest := value
	for rest != 0 {
		bit := uint8(bits.TrailingZeros64(rest))
		rest &^= 1 << bit
		i := slices.IndexFunc(t.Defs, func(d FlagDef) bool { return d.Bit == bit })
		if i < 0 {
			continue
		}
		d := t.Defs[i]
		f.Flags = append(f.Flags, Flag{
			Bit: bit, Value: strconv.FormatUint(1<<bit, 10),
			Name: d.Name, Label: d.Label, Source: d.Source,
		})
	}
	if unknown := value &^ t.mask(); unknown != 0 {
		f.Unknown = strconv.FormatUint(unknown, 10)
	}
	return f
}

func (t *FlagTable) mask() uint64 {
	var m uint64
	for _, d := range t.Defs {
		m |= 1 << d.Bit
	}
	return m
}

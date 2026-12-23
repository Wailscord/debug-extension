package debug

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/discord"
	"github.com/Wailscord/app/sdk/snowflake"
)

const (
	cdnBase   = "https://cdn.discordapp.com"
	mediaBase = "https://media.discordapp.net"
	appBase   = "https://discord.com"
	maxSize   = "4096"
)

type facts struct {
	now time.Time
	out []Fact
}

func (f *facts) add(key, label, value, kind string) {
	if value != "" {
		f.out = append(f.out, Fact{Key: key, Label: label, Value: value, Kind: kind})
	}
}

func (f *facts) time(key, label string, t time.Time) {
	f.out = append(f.out, Fact{Key: key, Label: label, Value: t.UTC().Format(time.RFC3339Nano), Kind: "time", Ms: t.UnixMilli()})
}

func (f *facts) timestamp(key, label, text string) (time.Time, bool) {
	if text == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		f.add(key, label, text, "text")
		return time.Time{}, false
	}
	f.time(key, label, t)
	return t, true
}

func (f *facts) since(key, label string, t time.Time) {
	d := f.now.Sub(t)
	f.out = append(f.out, Fact{Key: key, Label: label, Value: humanDuration(d), Kind: "duration", Ms: d.Milliseconds()})
}

func (f *facts) created(id snowflake.ID, ageLabel string) {
	if id == 0 {
		return
	}
	ts := id.Timestamp()
	f.time("created", "Created", ts)
	if ageLabel != "" {
		f.since("age", ageLabel, ts)
	}
}

func (r *Report) deriveFacts(n *node, st sdk.State, now time.Time, fields []string) []Fact {
	f := &facts{now: now, out: []Fact{}}
	var id snowflake.ID
	if r.Primary != nil {
		id = r.Primary.ID
	}
	ids := r.IDs
	switch r.Kind {
	case sdk.EntityUser:
		userFacts(f, id, n)
	case sdk.EntityMember:
		memberFacts(f, ids[0], ids[1], n)
	case sdk.EntityChannel:
		f.created(id, "Age")
		channelFacts(f, id, n, fields)
	case sdk.EntityGuild:
		f.created(id, "Age")
		guildFacts(f, id, n)
	case sdk.EntityMessage:
		f.created(id, "Sent")
		messageFacts(f, ids[0], id, n, st)
	case sdk.EntityAttachment, sdk.EntitySound, sdk.EntityStage, sdk.EntityApplication:
		f.created(id, "Age")
	case sdk.EntityRole:
		f.created(id, "Age")
		roleFacts(f, ids[0], id, n)
	case sdk.EntityEvent:
		f.created(id, "Age")
		f.timestamp("scheduled_start_time", "Starts", n.get("scheduled_start_time").scalar())
		f.timestamp("scheduled_end_time", "Ends", n.get("scheduled_end_time").scalar())
		f.add("jump_link", "Event link", appBase+"/events/"+ids[0].String()+"/"+id.String(), "link")
		f.add("image_url", "Cover", cdnImage("guild-events/"+id.String(), n.get("image").str()), "url")
	case sdk.EntityEmoji:
		f.created(ids[0], "Age")
		emojiFacts(f, ids[0], n)
	case sdk.EntitySticker:
		f.created(id, "Age")
		stickerFacts(f, id, n)
	}
	return f.out
}

func userFacts(f *facts, id snowflake.ID, n *node) {
	f.created(id, "Account age")
	disc := n.get("discriminator").str()
	if disc != "" && disc != "0" {
		f.add("tag", "Tag", n.get("username").str()+"#"+disc, "text")
	} else if u := n.get("username").str(); u != "" {
		f.add("tag", "Username", "@"+u, "text")
	}
	idx := defaultAvatarIndex(id, disc)
	f.add("default_avatar_index", "Default avatar index", strconv.Itoa(idx), "text")
	f.add("default_avatar_url", "Default avatar", fmt.Sprintf("%s/embed/avatars/%d.png", cdnBase, idx), "url")
	f.add("avatar_url", "Avatar", cdnImage("avatars/"+id.String(), n.get("avatar").str()), "url")
	f.add("banner_url", "Banner", cdnImage("banners/"+id.String(), n.get("banner").str()), "url")
	if asset := n.get("avatar_decoration_data").get("asset").str(); asset != "" {
		f.add("avatar_decoration_url", "Avatar decoration",
			cdnBase+"/avatar-decoration-presets/"+asset+".png?size="+maxSize+"&passthrough=true", "url")
	}
	if pg := n.get("primary_guild"); pg.get("badge").str() != "" {
		f.add("guild_tag_badge_url", "Server tag badge",
			cdnBase+"/clan-badges/"+pg.get("identity_guild_id").scalar()+"/"+pg.get("badge").str()+".png?size="+maxSize, "url")
	}
	f.add("accent_color", "Accent color", hexColor(n.get("accent_color").scalar()), "text")
	f.add("mention", "Mention", "<@"+id.String()+">", "markup")
	f.add("profile_link", "Profile link", appBase+"/users/"+id.String(), "link")
}

func defaultAvatarIndex(id snowflake.ID, disc string) int {
	if disc == "" || disc == "0" {
		return int((uint64(id) >> 22) % 6)
	}
	d, err := strconv.Atoi(disc)
	if err != nil {
		return 0
	}
	return d % 5
}

func memberFacts(f *facts, guildID, userID snowflake.ID, n *node) {
	f.created(userID, "Account age")
	if t, ok := f.timestamp("joined_at", "Joined server", n.get("joined_at").str()); ok {
		f.since("member_for", "Member for", t)
	}
	if t, ok := f.timestamp("premium_since", "Boosting since", n.get("premium_since").str()); ok {
		f.since("boosting_for", "Boosting for", t)
	}
	if text := n.get("communication_disabled_until").str(); text != "" {
		if t, err := time.Parse(time.RFC3339Nano, text); err == nil && t.After(f.now) {
			f.time("timeout_until", "Timed out until", t)
		}
	}
	base := "guilds/" + guildID.String() + "/users/" + userID.String()
	f.add("guild_avatar_url", "Server avatar", cdnImage(base+"/avatars", n.get("avatar").str()), "url")
	f.add("guild_banner_url", "Server banner", cdnImage(base+"/banners", n.get("banner").str()), "url")
	f.add("mention", "Mention", "<@"+userID.String()+">", "markup")
}

var channelTypeNames = map[string]string{
	"0": "GUILD_TEXT", "1": "DM", "2": "GUILD_VOICE", "3": "GROUP_DM", "4": "GUILD_CATEGORY",
	"5": "GUILD_ANNOUNCEMENT", "6": "GUILD_STORE", "7": "GUILD_LFG", "8": "LFG_GROUP_DM",
	"9": "THREAD_ALPHA", "10": "ANNOUNCEMENT_THREAD", "11": "PUBLIC_THREAD", "12": "PRIVATE_THREAD",
	"13": "GUILD_STAGE_VOICE", "14": "GUILD_DIRECTORY", "15": "GUILD_FORUM", "16": "GUILD_MEDIA",
	"17": "LOBBY", "18": "DM_SDK", "19": "MEDIA_THREAD", "20": "GUILD_SPACE", "21": "GUILD_APP",
}

func channelFacts(f *facts, id snowflake.ID, n *node, fields []string) {
	t := n.get("type").scalar()
	if t != "" {
		name := channelTypeNames[t]
		if name == "" {
			name = "UNKNOWN"
		}
		f.add("type", "Type", name+" ("+t+")", "text")
	}
	if t == "21" || t == "2" {
		if app, err := snowflake.Parse(n.get("application_id").scalar()); err == nil && app != 0 {
			f.time("application_created", "App created", app.Timestamp())
		}
	}
	if t == "15" || t == "16" {
		forumFacts(f, n, fields, t == "16")
	}
	guild := n.get("guild_id").scalar()
	if guild == "" {
		guild = "@me"
	}
	f.add("mention", "Mention", "<#"+id.String()+">", "markup")
	f.add("jump_link", "Link", appBase+"/channels/"+guild+"/"+id.String(), "link")
	if last, err := snowflake.Parse(n.get("last_message_id").scalar()); err == nil && last != 0 {
		f.time("last_message_at", "Last message", last.Timestamp())
	}
	f.timestamp("last_pin_at", "Last pin", n.get("last_pin_timestamp").str())
	f.add("icon_url", "Icon", cdnImage("channel-icons/"+id.String(), n.get("icon").str()), "url")
	if meta := n.get("thread_metadata"); meta.present() {
		f.timestamp("thread_created_at", "Thread created", meta.get("create_timestamp").str())
		f.timestamp("archive_at", "Archive state changed", meta.get("archive_timestamp").str())
		if m := meta.get("auto_archive_duration").scalar(); m != "" {
			f.add("auto_archive", "Auto archive after", m+" minutes", "text")
		}
	}
}

func forumFacts(f *facts, n *node, fields []string, media bool) {
	visible := func(key string) bool { return fields == nil || slices.Contains(fields, key) }
	flags, _ := parseBits(json.RawMessage(n.get("flags").scalar()))
	invites := flags&discord.ChannelFlagGameInvites != 0
	if visible("default_forum_layout") && visible("flags") {
		layout := "List"
		if media || invites || n.get("default_forum_layout").scalar() == "2" {
			layout = "Gallery"
		}
		f.add("default_forum_layout", "Default layout", layout, "text")
	}
	if visible("default_sort_order") && visible("flags") {
		sort := "Recent Activity"
		if invites || n.get("default_sort_order").scalar() == "1" {
			sort = "Creation Time"
		}
		f.add("default_sort_order", "Sort order", sort, "text")
	}
	if visible("default_tag_setting") {
		matching := "Match Some"
		if n.get("default_tag_setting").str() == "match_all" {
			matching = "Match All"
		}
		f.add("default_tag_setting", "Tag matching", matching, "text")
	}
}

func guildFacts(f *facts, id snowflake.ID, n *node) {
	if t, ok := f.timestamp("joined_at", "Joined", n.get("joined_at").str()); ok {
		f.since("member_for", "Member for", t)
	}
	f.add("icon_url", "Icon", cdnImage("icons/"+id.String(), n.get("icon").str()), "url")
	f.add("banner_url", "Banner", cdnImage("banners/"+id.String(), n.get("banner").str()), "url")
	f.add("splash_url", "Invite splash", cdnImage("splashes/"+id.String(), n.get("splash").str()), "url")
	f.add("discovery_splash_url", "Discovery splash",
		cdnImage("discovery-splashes/"+id.String(), n.get("discovery_splash").str()), "url")
	if owner := n.get("owner_id").scalar(); owner != "" {
		f.add("owner", "Owner", "<@"+owner+">", "markup")
	}
	if v := n.get("vanity_url_code").str(); v != "" {
		f.add("vanity_url", "Vanity invite", "https://discord.gg/"+v, "link")
	}
	if feats := n.get("features"); feats.present() {
		f.add("feature_count", "Features", strconv.Itoa(len(feats.vals)), "text")
	}
	f.add("jump_link", "Link", appBase+"/channels/"+id.String(), "link")
}

func themeFacts(f *facts, theme *node) {
	stops := theme.get("colors")
	if stops == nil || stops.kind != 'a' || len(stops.vals) == 0 || len(stops.vals) > 5 {
		return
	}
	number := func(key string) int {
		field := theme.get(key)
		if !field.present() && key == "gradient_angle" {
			return 0
		}
		if field == nil || field.kind != 'n' {
			return -1
		}
		value, err := strconv.Atoi(field.text)
		if err != nil {
			return -1
		}
		return value
	}
	var colors [5]string
	for i, stop := range stops.vals {
		colors[i] = stop.str()
	}
	palette := discord.SharedTheme{Colors: colors[:len(stops.vals)], BaseTheme: number("base_theme"), BaseMix: number("base_mix"), GradientAngle: number("gradient_angle")}
	if !palette.Valid() {
		return
	}
	mode := "Dark"
	if palette.BaseTheme == 2 {
		mode = "Light"
	}
	f.add("theme_mode", "Theme mode", mode, "text")
	f.add("theme_colors", "Theme colors", "#"+strings.Join(palette.Colors, ", #"), "text")
	f.add("theme_intensity", "Color intensity", strconv.Itoa(palette.BaseMix)+"%", "text")
	if len(palette.Colors) > 1 {
		f.add("theme_angle", "Gradient direction", strconv.Itoa(palette.GradientAngle)+"°", "text")
	}
}

func messageFacts(f *facts, channelID, id snowflake.ID, n *node, st sdk.State) {
	f.timestamp("edited_at", "Edited", n.get("edited_timestamp").str())
	if theme := n.get("shared_client_theme"); theme.present() {
		themeFacts(f, theme)
	}
	activity := n.get("activity").get("type").scalar()
	if (activity == "1" || activity == "5") && !n.get("activity_instance").present() {
		app, err := snowflake.Parse(n.get("application").get("id").scalar())
		if declared := n.get("application_id"); err == nil && app != 0 && (!declared.present() || declared.scalar() == app.String()) {
			kind := "Invite to Join"
			if activity == "5" {
				kind = "Ask to Join"
			}
			f.add("game_action", "Game action", kind, "text")
			f.time("game_invite_expires_at", "Latest expiry", discord.GameInviteExpiry(id))
		}
	}
	guild := n.get("guild_id").scalar()
	if guild == "" {
		if info, ok := st.ChannelInfo(channelID); ok && info.GuildID != 0 {
			guild = info.GuildID.String()
		}
	}
	if guild == "" {
		guild = "@me"
	}
	f.add("jump_link", "Link", appBase+"/channels/"+guild+"/"+channelID.String()+"/"+id.String(), "link")
	if author := n.get("author"); author.present() {
		aid, _ := snowflake.Parse(author.get("id").scalar())
		f.add("author", "Author", "<@"+aid.String()+">", "markup")
		if aid != 0 {
			f.since("author_age", "Author account age", aid.Timestamp())
		}
	}
	if w := n.get("webhook_id").scalar(); w != "" {
		f.add("webhook", "Sent by webhook", w, "text")
	}
	if nonce := n.get("nonce").scalar(); nonce != "" {
		f.add("nonce", "Nonce", nonce, "text")
	}
}

func roleFacts(f *facts, guildID, id snowflake.ID, n *node) {
	if id == guildID {
		f.add("mention", "Mention", "@everyone", "markup")
	} else {
		f.add("mention", "Mention", "<@&"+id.String()+">", "markup")
	}
	color := hexColor(n.get("color").scalar())
	var secondary, tertiary string
	if colors := n.get("colors"); colors.get("primary_color").present() {
		primary := hexColor(colors.get("primary_color").scalar())
		secondary = hexColor(colors.get("secondary_color").scalar())
		tertiary = hexColor(colors.get("tertiary_color").scalar())
		switch {
		case primary == "#a9c9ff" && secondary == "#ffbbec" && tertiary == "#ffc3a0":
			f.add("role_style", "Role style", "Holographic", "text")
		case primary != "" && secondary != "" && !colors.get("tertiary_color").present():
			f.add("role_style", "Role style", "Gradient", "text")
		case !colors.get("secondary_color").present() && !colors.get("tertiary_color").present() &&
			(primary != "" || colors.get("primary_color").scalar() == "0"):
			f.add("role_style", "Role style", "Solid", "text")
		}
		if primary != "" {
			color = primary
		}
	}
	f.add("color", "Color", color, "text")
	f.add("secondary_color", "Secondary color", secondary, "text")
	f.add("tertiary_color", "Tertiary color", tertiary, "text")
	f.add("unicode_emoji", "Unicode emoji", n.get("unicode_emoji").str(), "text")
	f.add("icon_url", "Icon", cdnImage("role-icons/"+id.String(), n.get("icon").str()), "url")
	tags := n.get("tags")
	if bot := tags.get("bot_id").scalar(); bot != "" {
		f.add("managed_by", "Managed by", "<@"+bot+">", "markup")
	}
	if tags.get("premium_subscriber") != nil {
		f.add("booster_role", "Server Booster role", "yes", "text")
	}
	if i := tags.get("integration_id").scalar(); i != "" {
		f.add("integration", "Integration", i, "text")
	}
}

func emojiFacts(f *facts, id snowflake.ID, n *node) {
	animated := n.get("animated").truthy()
	ext, prefix := "png", ""
	if animated {
		ext, prefix = "gif", "a"
	}
	f.add("url", "Image", cdnBase+"/emojis/"+id.String()+"."+ext+"?size="+maxSize, "url")
	if name := n.get("name").str(); name != "" {
		f.add("markup", "Markup", "<"+prefix+":"+name+":"+id.String()+">", "markup")
	}
	if u := n.get("user").get("id").scalar(); u != "" {
		f.add("uploader", "Uploaded by", "<@"+u+">", "markup")
	}
}

func stickerFacts(f *facts, id snowflake.ID, n *node) {
	switch n.get("format_type").scalar() {
	case "3":
		f.add("url", "Lottie", appBase+"/stickers/"+id.String()+".json", "url")
	case "4":
		f.add("url", "Image", mediaBase+"/stickers/"+id.String()+".gif?size="+maxSize, "url")
	default:
		f.add("url", "Image", mediaBase+"/stickers/"+id.String()+".png?size="+maxSize, "url")
	}
	if u := n.get("user").get("id").scalar(); u != "" {
		f.add("uploader", "Uploaded by", "<@"+u+">", "markup")
	}
}

func cdnImage(path, hash string) string {
	if hash == "" {
		return ""
	}
	ext := "png"
	if strings.HasPrefix(hash, "a_") {
		ext = "gif"
	}
	return cdnBase + "/" + path + "/" + hash + "." + ext + "?size=" + maxSize
}

func hexColor(text string) string {
	v, err := strconv.ParseUint(text, 10, 24)
	if err != nil || v == 0 {
		return ""
	}
	return fmt.Sprintf("#%06x", v)
}

func humanDuration(d time.Duration) string {
	if d < 0 {
		return "in " + humanDuration(-d)
	}
	const day = 24 * time.Hour
	units := []struct {
		size time.Duration
		name string
	}{{365 * day, "y"}, {day, "d"}, {time.Hour, "h"}, {time.Minute, "m"}, {time.Second, "s"}}
	var parts []string
	for _, u := range units {
		if d >= u.size {
			parts = append(parts, strconv.FormatInt(int64(d/u.size), 10)+u.name)
			d %= u.size
		}
		if len(parts) == 2 {
			break
		}
	}
	if len(parts) == 0 {
		return "0s"
	}
	return strings.Join(parts, " ")
}

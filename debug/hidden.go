package debug

import "github.com/Wailscord/app/sdk"

func set(keys ...string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

var displayed = map[sdk.Entity]map[string]bool{
	sdk.EntityUser: set("username", "global_name", "discriminator", "avatar", "banner", "accent_color",
		"bot", "avatar_decoration_data", "display_name_styles", "primary_guild", "clan", "collectibles",
		"bio", "pronouns", "banner_color"),
	sdk.EntityMember: set("nick", "avatar", "banner", "roles", "joined_at", "premium_since",
		"communication_disabled_until", "user", "bio", "pronouns", "avatar_decoration_data", "collectibles",
		"display_name_styles"),
	sdk.EntityChannel: set("name", "topic", "type", "position", "parent_id", "nsfw", "rate_limit_per_user",
		"recipients", "icon", "owner_id", "available_tags", "default_reaction_emoji", "thread_metadata",
		"message_count", "member_count", "bitrate", "user_limit", "rtc_region", "video_quality_mode",
		"default_auto_archive_duration", "default_thread_rate_limit_per_user", "default_sort_order",
		"default_forum_layout", "default_tag_setting", "applied_tags", "total_message_sent", "permission_overwrites", "status"),
	sdk.EntityGuild: set("name", "icon", "banner", "splash", "discovery_splash", "description", "owner_id",
		"roles", "emojis", "stickers", "channels", "threads", "members", "premium_tier",
		"premium_subscription_count", "member_count", "verification_level", "default_message_notifications",
		"explicit_content_filter", "mfa_level", "system_channel_id", "system_channel_flags", "rules_channel_id",
		"public_updates_channel_id", "safety_alerts_channel_id", "afk_channel_id", "afk_timeout",
		"vanity_url_code", "preferred_locale", "premium_progress_bar_enabled", "guild_scheduled_events",
		"voice_states", "presences", "soundboard_sounds", "properties"),
	sdk.EntityMessage: set("content", "author", "timestamp", "edited_timestamp", "attachments", "embeds",
		"reactions", "mentions", "mention_roles", "mention_everyone", "mention_channels", "pinned", "type",
		"message_reference", "referenced_message", "components", "sticker_items", "stickers", "poll", "thread",
		"member", "message_snapshots", "interaction_metadata", "interaction", "call", "activity",
		"role_subscription_data", "resolved", "soundboard_sounds", "shared_client_theme"),
	sdk.EntityAttachment: set("filename", "description", "size", "duration_secs"),
	sdk.EntityRole: set("name", "color", "colors", "hoist", "icon", "unicode_emoji", "mentionable",
		"permissions", "position", "managed"),
	sdk.EntityEvent: set("name", "description", "image", "creator", "scheduled_start_time", "scheduled_end_time",
		"status", "entity_type", "entity_metadata", "user_count", "recurrence_rule"),
	sdk.EntityApplication: set("name"),
	sdk.EntityStage:       set("topic"),
	sdk.EntitySound:       set("name", "volume", "user", "emoji_id", "emoji_name"),
	sdk.EntityEmoji:       set("name", "animated", "available", "roles", "user"),
	sdk.EntitySticker: set("name", "description", "tags", "format_type", "available", "user",
		"pack_id"),
}

func hiddenFields(kind sdk.Entity, n *node) []HiddenField {
	out := []HiddenField{}
	if n.kind != 'o' {
		return out
	}
	shown := displayed[kind]
	for i, k := range n.keys {
		if shown[k] {
			continue
		}
		v := n.vals[i]
		out = append(out, HiddenField{Field: k, Type: v.typeName(), Value: v})
	}
	return out
}

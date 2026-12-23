package debug

import (
	"context"
	"fmt"
	"slices"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/discord"
)

func (s *Inspector) callTool(ctx context.Context, call sdk.ToolCall) (any, error) {
	if len(call.Targets) != 1 {
		return nil, fmt.Errorf("%s needs one object", call.Name)
	}
	t := call.Targets[0]
	report, err := s.Inspect(ctx, InspectArgs{Kind: t.Kind, IDs: t.IDs, ScalarFields: s.agentFields(t),
		EventChannel: &t.ChannelID, ExpressionGuild: t.GuildID, ChannelApplication: t.ApplicationID})
	if err != nil {
		return nil, fmt.Errorf("%s not found", t.Kind)
	}
	return report, nil
}

func (s *Inspector) agentFields(t sdk.ToolTarget) []string {
	fields := kindFields(t.Kind)
	if t.Kind != sdk.EntityChannel {
		return fields
	}
	if t.DM {
		fields = slices.DeleteFunc(fields, func(key string) bool { return key == "guild_id" })
	}
	if t.ApplicationID != 0 {
		fields = append(fields, "application_id")
	}
	if info, ok := s.discord.State().ChannelInfo(t.IDs[0]); ok && (info.Type == discord.ChannelGuildForum || info.Type == discord.ChannelGuildMedia) {
		fields = append(fields, "default_forum_layout", "default_sort_order", "default_tag_setting")
	}
	if !t.HistoryDenied {
		fields = append(fields, "last_message_id", "last_pin_timestamp", "message_count")
	}
	return fields
}

func kindFields(kind sdk.Entity) []string {
	switch kind {
	case sdk.EntityMember:
		return []string{"user_id", "guild_id", "joined_at", "flags"}
	case sdk.EntityRole:
		return []string{"id", "guild_id", "name", "flags", "permissions", "color", "position", "managed", "hoist", "mentionable"}
	case sdk.EntityAttachment:
		return []string{
			"id", "filename", "size", "content_type", "width", "height", "duration_secs", "flags", "ephemeral",
		}
	case sdk.EntityEmoji:
		return []string{"id", "guild_id", "name", "animated", "managed", "require_colons", "available"}
	case sdk.EntitySticker:
		return []string{"id", "guild_id", "name", "type", "format_type", "available"}
	case sdk.EntitySound:
		return []string{"sound_id", "guild_id", "name", "volume", "available"}
	case sdk.EntityApplication:
		return []string{"id", "name", "flags_new", "flags", "is_discoverable", "max_participants"}
	case sdk.EntityStage:
		return []string{"id", "channel_id", "guild_id", "privacy_level", "discoverable_disabled"}
	case sdk.EntityEvent:
		return []string{
			"id", "guild_id", "channel_id", "name", "entity_type", "status", "privacy_level",
			"scheduled_start_time", "scheduled_end_time", "user_count",
		}
	default:
		return []string{
			"id", "type", "guild_id", "channel_id", "user_id", "owner_id",
			"username", "global_name", "discriminator", "name", "bot", "flags", "public_flags",
			"permissions", "color", "position", "timestamp", "edited_timestamp", "joined_at",
			"rate_limit_per_user", "member_count",
			"pinned", "mention_everyone", "managed", "hoist", "mentionable", "animated", "available",
		}
	}
}

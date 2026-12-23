package debug

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/snowflake"
)

const (
	MethodInspect     = "inspect"
	MethodSnowflake   = "snowflake"
	MethodPermissions = "permissions"
	MethodFlags       = "flags"
	MethodRecent      = "recent"
)

var methods = []string{MethodInspect, MethodSnowflake, MethodPermissions, MethodFlags, MethodRecent}

type InspectArgs struct {
	Kind               sdk.Entity     `json:"kind"`
	IDs                []snowflake.ID `json:"ids"`
	ScalarFields       []string       `json:"scalarFields"`
	EventChannel       *snowflake.ID  `json:"eventChannel,omitempty"`
	ExpressionGuild    snowflake.ID   `json:"expressionGuild,omitzero"`
	ChannelApplication snowflake.ID   `json:"channelApplication,omitzero"`
}

type SnowflakeArgs struct {
	ID snowflake.ID `json:"id"`
}

type PermissionsArgs struct {
	GuildID   snowflake.ID `json:"guildId"`
	ChannelID snowflake.ID `json:"channelId"`
	UserID    snowflake.ID `json:"userId"`
}

type FlagsArgs struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

type RecentArgs struct {
	Limit int    `json:"limit"`
	Type  string `json:"type"`
}

type Inspector struct {
	discord sdk.Discord
	now     func() time.Time
	rec     *recorder
}

func newInspector(discord sdk.Discord, rec *recorder) *Inspector {
	return &Inspector{discord: discord, now: time.Now, rec: rec}
}

func (s *Inspector) Call(ctx context.Context, method string, args json.RawMessage) (any, error) {
	switch method {
	case MethodInspect:
		a, err := decodeArgs[InspectArgs](args)
		if err != nil {
			return nil, err
		}
		return s.Inspect(ctx, a)
	case MethodSnowflake:
		a, err := decodeArgs[SnowflakeArgs](args)
		if err != nil {
			return nil, err
		}
		if a.ID.IsZero() {
			return nil, errors.New("id is required")
		}
		return s.Snowflake(a.ID), nil
	case MethodPermissions:
		a, err := decodeArgs[PermissionsArgs](args)
		if err != nil {
			return nil, err
		}
		return s.Permissions(ctx, a.GuildID, a.ChannelID, a.UserID)
	case MethodFlags:
		a, err := decodeArgs[FlagsArgs](args)
		if err != nil {
			return nil, err
		}
		v, ok := parseBits(a.Value)
		if !ok {
			return nil, fmt.Errorf("value %s is not a bit field", a.Value)
		}
		return DecodeFlags(a.Type, v)
	case MethodRecent:
		a, err := decodeArgs[RecentArgs](args)
		if err != nil {
			return nil, err
		}
		return s.rec.list(a.Limit, a.Type), nil
	}
	return nil, fmt.Errorf("%w: %s", sdk.ErrUnknownMethod, method)
}

func decodeArgs[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 || string(raw) == "null" {
		return v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("invalid arguments: %w", err)
	}
	return v, nil
}

type SnowflakeReport struct {
	snowflake.Info
	AgeMs int64  `json:"ageMs"`
	Age   string `json:"age"`
}

func (s *Inspector) Snowflake(id snowflake.ID) SnowflakeReport {
	info := id.Decode()
	age := s.now().Sub(info.Timestamp)
	return SnowflakeReport{Info: info, AgeMs: age.Milliseconds(), Age: humanDuration(age)}
}

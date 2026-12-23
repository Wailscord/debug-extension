package debug

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/discord"
	"github.com/Wailscord/app/sdk/snowflake"
)

type Report struct {
	Kind          sdk.Entity        `json:"kind"`
	IDs           []snowflake.ID    `json:"ids"`
	Source        string            `json:"source"`
	Route         string            `json:"route,omitempty"`
	Raw           json.RawMessage   `json:"raw"`
	Primary       *SnowflakeField   `json:"primary,omitempty"`
	Snowflakes    []SnowflakeField  `json:"snowflakes"`
	Flags         []FlagField       `json:"flags"`
	Permissions   []PermissionField `json:"permissions"`
	Computed      *Breakdown        `json:"computed,omitempty"`
	ComputedError string            `json:"computedError,omitempty"`
	Facts         []Fact            `json:"facts"`
	Hidden        []HiddenField     `json:"hidden"`
}

type SnowflakeField struct {
	Path string `json:"path"`
	snowflake.Info
}

type Fact struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
	Kind  string `json:"kind"`
	Ms    int64  `json:"ms,omitempty"`
}

type HiddenField struct {
	Field string `json:"field"`
	Type  string `json:"type"`
	Value *node  `json:"value"`
}

var idCounts = map[sdk.Entity][2]int{
	sdk.EntityUser:        {1, 1},
	sdk.EntityGuild:       {1, 1},
	sdk.EntityChannel:     {1, 1},
	sdk.EntityMessage:     {2, 2},
	sdk.EntityAttachment:  {3, 3},
	sdk.EntityMember:      {2, 2},
	sdk.EntityRole:        {2, 2},
	sdk.EntityEvent:       {2, 2},
	sdk.EntityStage:       {2, 2},
	sdk.EntityApplication: {2, 2},
	sdk.EntitySound:       {2, 2},
	sdk.EntityEmoji:       {1, 2},
	sdk.EntitySticker:     {1, 2},
}

func (s *Inspector) Inspect(ctx context.Context, args InspectArgs) (*Report, error) {
	kind, ids := args.Kind, args.IDs
	n, ok := idCounts[kind]
	if !ok {
		return nil, fmt.Errorf("unknown kind %q", kind)
	}
	if len(ids) < n[0] || len(ids) > n[1] {
		return nil, fmt.Errorf("%s takes %d to %d ids, got %d", kind, n[0], n[1], len(ids))
	}
	for _, id := range ids {
		if id == 0 {
			return nil, fmt.Errorf("%s requires nonzero IDs", kind)
		}
	}
	login := s.discord.CurrentLogin()
	if want, pinned := sdk.LoginOf(ctx); login.AccountID == 0 || pinned && want != login {
		return nil, sdk.ErrOffline
	}
	r, err := s.report(sdk.WithLogin(ctx, login), args)
	if s.discord.CurrentLogin() != login {
		return nil, sdk.ErrOffline
	}
	return r, err
}

func (s *Inspector) report(ctx context.Context, args InspectArgs) (*Report, error) {
	kind, ids := args.Kind, args.IDs
	result, err := s.resolve(ctx, args)
	if err != nil {
		return nil, err
	}
	raw := result.raw
	tree, err := inspectObject(raw, kind, ids)
	if err != nil {
		return nil, err
	}
	idField := "id"
	switch kind {
	case sdk.EntityApplication:
		tree, err = applicationFields(tree)
		if err != nil {
			return nil, err
		}
	case sdk.EntityChannel:
		if !channelVisible(s.discord.State(), tree, ids[0], args.ChannelApplication) {
			return nil, fmt.Errorf("channel %s not found", ids[0])
		}
	case sdk.EntityEvent:
		if !eventVisible(s.discord.State(), tree, args) {
			return nil, fmt.Errorf("event %s not found", ids[1])
		}
	case sdk.EntityStage:
		if !stageVisible(ctx, s.discord.State(), tree, ids[0], ids[1]) {
			return nil, fmt.Errorf("stage %s not found", ids[1])
		}
	case sdk.EntityEmoji, sdk.EntitySticker:
		if kind == sdk.EntityEmoji && result.source == "rest" && result.guild == 0 {
			owner := strings.ToLower(tree.get("type").str())
			if (owner != "guild" && owner != "application") || !tree.get(owner).get("id").present() || tree.get("id").present() {
				return nil, fmt.Errorf("emoji %s source not found", ids[0])
			}
		} else if guild := tree.get("guild_id"); tree.get("id").scalar() != ids[0].String() ||
			result.guild != 0 && guild.present() && guild.scalar() != result.guild.String() {
			return nil, fmt.Errorf("%s %s not found", kind, ids[0])
		}
	case sdk.EntitySound:
		idField = "sound_id"
		if tree.get("guild_id").scalar() != ids[0].String() || tree.get(idField).scalar() != ids[1].String() {
			return nil, fmt.Errorf("sound %s not found", ids[1])
		}
	}
	redacted := redact(tree)
	if args.ScalarFields != nil || redacted || kind == sdk.EntityApplication {
		if args.ScalarFields != nil {
			tree = tree.projectScalars(args.ScalarFields)
		}
		raw, err = tree.MarshalJSON()
		if err != nil {
			return nil, err
		}
	}
	r := &Report{
		Kind: kind, IDs: ids, Source: result.source, Route: result.route, Raw: raw,
		Snowflakes: []SnowflakeField{}, Flags: []FlagField{}, Permissions: []PermissionField{},
	}
	now := s.now()
	w := walker{root: kind, now: now, r: r}
	w.walk(tree, "", "")
	if id, err := snowflake.Parse(tree.get(idField).scalar()); err == nil && id != 0 {
		r.Primary = &SnowflakeField{Path: idField, Info: id.Decode()}
	}
	r.Facts = r.deriveFacts(tree, s.discord.State(), now, args.ScalarFields)
	r.Hidden = hiddenFields(kind, tree)
	if args.ScalarFields == nil {
		s.attachBreakdown(ctx, r, kind, ids, tree)
	}
	return r, nil
}

func inspectObject(raw json.RawMessage, kind sdk.Entity, ids []snowflake.ID) (*node, error) {
	n, err := parseTree(raw)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", kind, err)
	}
	var match bool
	switch kind {
	case sdk.EntityUser, sdk.EntityGuild, sdk.EntityChannel:
		match = n.get("id").scalar() == ids[0].String()
	case sdk.EntityApplication:
		match = n.get("id").str() == ids[1].String()
	case sdk.EntityMessage:
		match = n.get("channel_id").scalar() == ids[0].String() && n.get("id").scalar() == ids[1].String()
	case sdk.EntityMember, sdk.EntityRole:
		guild := n.get("guild_id")
		match = !guild.present() || guild.scalar() == ids[0].String()
		if kind == sdk.EntityRole {
			match = match && n.get("id").scalar() == ids[1].String()
		} else {
			uid, user := n.get("user_id"), n.get("user")
			want := ids[1].String()
			match = match && (uid.present() || user.present()) && (!uid.present() || uid.scalar() == want) &&
				(!user.present() || user.get("id").scalar() == want)
		}
	default:
		return n, nil
	}
	if !match {
		return nil, fmt.Errorf("%s %s not found", kind, ids[len(ids)-1])
	}
	return n, nil
}

func (s *Inspector) attachBreakdown(ctx context.Context, r *Report, kind sdk.Entity, ids []snowflake.ID, tree *node) {
	var (
		b   Breakdown
		err error
	)
	switch kind {
	case sdk.EntityChannel:
		if tree.get("guild_id").scalar() == "" {
			return
		}
		b, err = s.permissions(ctx, 0, ids[0], 0, loaded{kind, tree})
	case sdk.EntityGuild:
		b, err = s.permissions(ctx, ids[0], 0, 0, loaded{kind, tree})
	case sdk.EntityMember:
		b, err = s.permissions(ctx, ids[0], 0, ids[1], loaded{kind, tree})
	default:
		return
	}
	if err != nil {
		r.ComputedError = err.Error()
		return
	}
	r.Computed = &b
}

func channelVisible(st sdk.State, tree *node, id, expectedApp snowflake.ID) bool {
	room, ok := st.ChannelInfo(id)
	if ok && (room.ID != id || room.ViewDenied) {
		return false
	}
	kind, app := tree.get("type").scalar(), tree.get("application_id")
	assigned := kind == "21" || kind == "2" && app.present()
	if !assigned && expectedApp == 0 && (!ok || room.Type != discord.ChannelGuildApp && room.AppBinding().ApplicationID == 0) {
		return true
	}
	if !ok || kind != strconv.Itoa(room.Type) || room.GuildID == 0 || tree.get("guild_id").scalar() != room.GuildID.String() {
		return false
	}
	if room.Type == discord.ChannelGuildApp && room.ApplicationID == 0 {
		return !app.present() && expectedApp == 0
	}
	binding := room.AppBinding()
	return binding.ApplicationID != 0 && app.scalar() == binding.ApplicationID.String() && (expectedApp == 0 || expectedApp == binding.ApplicationID)
}

func stageVisible(ctx context.Context, st sdk.State, stage *node, channelID, stageID snowflake.ID) bool {
	room, ok := st.ChannelInfo(channelID)
	if !ok || room.ID != channelID || room.Type != discord.ChannelGuildStageVoice || room.ViewDenied ||
		stageID == 0 || room.StageID != stageID || !st.CanViewGuild(room.GuildID) {
		return false
	}
	if stage.get("id").scalar() != stageID.String() || stage.get("channel_id").scalar() != channelID.String() ||
		stage.get("guild_id").scalar() != room.GuildID.String() {
		return false
	}
	var me struct {
		ID snowflake.ID `json:"id"`
	}
	raw, ok := st.Me()
	login, _ := sdk.LoginOf(ctx)
	return ok && json.Unmarshal(raw, &me) == nil && me.ID != 0 && me.ID == login.AccountID
}

func eventVisible(st sdk.State, event *node, args InspectArgs) bool {
	guildID, id := args.IDs[0], args.IDs[1]
	if event.get("guild_id").scalar() != guildID.String() || event.get("id").scalar() != id.String() {
		return false
	}
	if status := event.get("status").scalar(); status != "1" && status != "2" {
		return false
	}
	channel := event.get("channel_id")
	kind := event.get("entity_type").scalar()
	if kind == "3" {
		return !channel.present() && (args.EventChannel == nil || *args.EventChannel == 0)
	}
	channelID, err := snowflake.Parse(channel.scalar())
	if err != nil || channelID == 0 || args.EventChannel != nil && *args.EventChannel != channelID {
		return false
	}
	room, ok := st.ChannelInfo(channelID)
	if !ok || room.GuildID != guildID || room.ViewDenied {
		return false
	}
	return kind == "1" && room.Type == discord.ChannelGuildStageVoice ||
		kind == "2" && room.Type == discord.ChannelGuildVoice
}

type resolvedObject struct {
	raw    json.RawMessage
	source string
	route  string
	guild  snowflake.ID
}

func (s *Inspector) resolve(ctx context.Context, args InspectArgs) (resolvedObject, error) {
	kind, ids := args.Kind, args.IDs
	if kind == sdk.EntityApplication {
		return s.application(ctx, ids[0], ids[1])
	}
	if kind != sdk.EntityMessage && kind != sdk.EntityAttachment {
		return s.lookup(ctx, args)
	}
	room, known := s.discord.State().ChannelInfo(ids[0])
	if known && !historyVisible(room, ids[0]) {
		return resolvedObject{}, fmt.Errorf("message %s not found", ids[1])
	}
	parent, err := s.lookup(ctx, InspectArgs{Kind: sdk.EntityMessage, IDs: ids[:2]})
	if err != nil {
		return resolvedObject{}, err
	}
	current, ok := s.discord.State().ChannelInfo(ids[0])
	if !ok && (known || parent.source == "cache") || ok && !historyVisible(current, ids[0]) {
		return resolvedObject{}, fmt.Errorf("message %s not found", ids[1])
	}
	if args.ScalarFields != nil {
		var m struct {
			Flags discord.FlexInt `json:"flags"`
		}
		if json.Unmarshal(parent.raw, &m) != nil || m.Flags&discord.MessageFlagsLocalOnly != 0 {
			return resolvedObject{}, fmt.Errorf("message %s not found", ids[1])
		}
	}
	if kind == sdk.EntityAttachment {
		file, ok := discord.AttachmentJSON(parent.raw, ids[0], ids[1], ids[2])
		if !ok {
			return resolvedObject{}, fmt.Errorf("attachment %s not found on message %s", ids[2], ids[1])
		}
		parent.raw = file
	}
	return parent, nil
}

func historyVisible(room sdk.ChannelInfo, id snowflake.ID) bool {
	return room.ID == id && room.Type != discord.ChannelGuildCategory && !room.ViewDenied && !room.HistoryDenied
}

func (s *Inspector) lookup(ctx context.Context, args InspectArgs) (resolvedObject, error) {
	kind, ids := args.Kind, args.IDs
	d := s.discord
	st := d.State()
	var guild snowflake.ID
	switch kind {
	case sdk.EntityGuild, sdk.EntityMember, sdk.EntityRole, sdk.EntityEvent:
		guild = ids[0]
	case sdk.EntityEmoji, sdk.EntitySticker:
		if len(ids) == 2 {
			guild = ids[1]
		}
	}
	if guild != 0 && !st.CanViewGuild(guild) {
		return resolvedObject{}, fmt.Errorf("server %s unavailable", guild)
	}
	if kind == sdk.EntityEmoji || kind == sdk.EntitySticker {
		raw, owner := st.GuildExpression(kind, ids[0])
		if owner != 0 || args.ExpressionGuild != 0 {
			if raw == nil || owner == 0 || guild != 0 && guild != owner ||
				args.ExpressionGuild != 0 && args.ExpressionGuild != owner || !st.CanViewGuild(owner) {
				return resolvedObject{}, fmt.Errorf("%s %s not found", kind, ids[0])
			}
			return resolvedObject{raw: raw, source: "cache", guild: owner}, nil
		}
	} else if raw, ok := st.Lookup(kind, ids...); ok {
		return resolvedObject{raw: raw, source: "cache"}, nil
	}
	if kind == sdk.EntityChannel && args.ChannelApplication != 0 {
		return resolvedObject{}, fmt.Errorf("channel %s not found", ids[0])
	}
	if kind == sdk.EntitySound || kind == sdk.EntityStage || kind == sdk.EntityEvent && args.EventChannel != nil {
		return resolvedObject{}, fmt.Errorf("%s %s not found", kind, ids[1])
	}
	path, query := restRoute(kind, ids)
	body, err := d.Request(ctx, "GET", path, query, nil)
	if err != nil {
		return resolvedObject{}, fmt.Errorf("%s is not cached and fetching %s failed: %w", kind, path, err)
	}
	if guild != 0 && !d.State().CanViewGuild(guild) {
		return resolvedObject{}, fmt.Errorf("server %s unavailable", guild)
	}
	if kind == sdk.EntityMessage || kind == sdk.EntityEvent {
		body, err = pickObject(body, kind, ids[1])
		if err != nil {
			return resolvedObject{}, err
		}
	}
	return resolvedObject{raw: body, source: "rest", route: path, guild: guild}, nil
}

func restRoute(kind sdk.Entity, ids []snowflake.ID) (string, url.Values) {
	switch kind {
	case sdk.EntityUser:
		return "/users/" + ids[0].String(), nil
	case sdk.EntityGuild:
		return "/guilds/" + ids[0].String(), nil
	case sdk.EntityChannel:
		return "/channels/" + ids[0].String(), nil
	case sdk.EntityMessage:
		return "/channels/" + ids[0].String() + "/messages", url.Values{"around": {ids[1].String()}, "limit": {"1"}}
	case sdk.EntityMember:
		return "/guilds/" + ids[0].String() + "/members/" + ids[1].String(), nil
	case sdk.EntityRole:
		return "/guilds/" + ids[0].String() + "/roles/" + ids[1].String(), nil
	case sdk.EntityEvent:
		return "/guilds/" + ids[0].String() + "/scheduled-events", url.Values{"with_user_count": {"true"}}
	case sdk.EntityEmoji:
		if len(ids) > 1 {
			return "/guilds/" + ids[1].String() + "/emojis/" + ids[0].String(), nil
		}
		return "/emojis/" + ids[0].String() + "/source", nil
	case sdk.EntitySticker:
		if len(ids) > 1 {
			return "/guilds/" + ids[1].String() + "/stickers/" + ids[0].String(), nil
		}
		return "/stickers/" + ids[0].String(), nil
	}
	return "", nil
}

func pickObject(body json.RawMessage, kind sdk.Entity, id snowflake.ID) (json.RawMessage, error) {
	var objects []json.RawMessage
	if err := json.Unmarshal(body, &objects); err != nil {
		return nil, fmt.Errorf("decode %ss: %w", kind, err)
	}
	for _, m := range objects {
		var head struct {
			ID snowflake.ID `json:"id"`
		}
		if json.Unmarshal(m, &head) == nil && head.ID == id {
			return m, nil
		}
	}
	return nil, fmt.Errorf("%s %s not found", kind, id)
}

type walker struct {
	root sdk.Entity
	now  time.Time
	r    *Report
}

func (w *walker) walk(n *node, path, field string) {
	switch n.kind {
	case 'o':
		for i, key := range n.keys {
			w.visit(n.vals[i], joinPath(path, key), field, key)
		}
	case 'a':
		for i, v := range n.vals {
			p := path + "[" + strconv.Itoa(i) + "]"
			if v.kind == 's' && isIDListKey(field) {
				w.addID(p, v.text)
				continue
			}
			w.walk(v, p, field)
		}
	}
}

func (w *walker) visit(v *node, path, parent, key string) {
	switch v.kind {
	case 'o', 'a':
		w.walk(v, path, key)
		return
	case 's':
		if isIDKey(key) {
			w.addID(path, v.text)
		}
	}
	text := v.scalar()
	if text == "" {
		return
	}
	if table := flagTableFor(w.root, parent, key); table != "" {
		if bitsV, ok := parseBits(json.RawMessage(text)); ok {
			f := flagTables[table].decode(bitsV)
			f.Path = path
			w.r.Flags = append(w.r.Flags, f)
		}
	}
	if isPermissionKey(parent, key) {
		if bitsV, ok := parseBits(json.RawMessage(text)); ok {
			w.r.Permissions = append(w.r.Permissions, PermissionField{
				Path: path, Value: formatBits(bitsV), Names: permissionNames(discord.Permissions(bitsV)),
			})
		}
	}
}

func (w *walker) addID(path, text string) {
	if len(text) < 15 || len(text) > 20 {
		return
	}
	id, err := snowflake.Parse(text)
	if err != nil || id.Timestamp().After(w.now.Add(24*time.Hour)) {
		return
	}
	w.r.Snowflakes = append(w.r.Snowflakes, SnowflakeField{Path: path, Info: id.Decode()})
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func isIDKey(key string) bool {
	return key == "id" || (strings.HasSuffix(key, "_id") && key != "custom_id" && key != "session_id")
}

func isIDListKey(key string) bool {
	switch key {
	case "roles", "mention_roles", "applied_tags", "recipient_ids", "mention_channels":
		return true
	}
	return strings.HasSuffix(key, "_ids")
}

func flagTableFor(root sdk.Entity, parent, key string) string {
	switch key {
	case "public_flags":
		return TableUser
	case "system_channel_flags":
		return TableSystemChannel
	case "flags_new":
		if parent == "" && root == sdk.EntityApplication {
			return TableApplication
		}
		return ""
	case "flags":
	default:
		return ""
	}
	switch parent {
	case "":
		switch root {
		case sdk.EntityUser:
			return TableUser
		case sdk.EntityMessage:
			return TableMessage
		case sdk.EntityAttachment:
			return TableAttachment
		case sdk.EntityChannel:
			return TableChannel
		case sdk.EntityMember:
			return TableMember
		case sdk.EntityRole:
			return TableRole
		case sdk.EntityApplication:
			return TableApplication
		}
	case "author", "user", "users", "mentions", "recipients", "creator", "owner", "bot":
		return TableUser
	case "member", "members":
		return TableMember
	case "attachments":
		return TableAttachment
	case "referenced_message", "message", "messages":
		return TableMessage
	case "thread", "threads", "channel", "channels":
		return TableChannel
	case "roles":
		return TableRole
	case "application":
		return TableApplication
	}
	return ""
}

func isPermissionKey(parent, key string) bool {
	if key == "allow" || key == "deny" {
		return parent == "permission_overwrites"
	}
	return key == "permissions" || key == "permissions_new" || strings.HasSuffix(key, "_permissions")
}

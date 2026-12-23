package debug

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/discord"
	"github.com/Wailscord/app/sdk/snowflake"
)

func (s *Inspector) Permissions(ctx context.Context, guildID, channelID, userID snowflake.ID) (Breakdown, error) {
	return s.permissions(ctx, guildID, channelID, userID, loaded{})
}

type loaded struct {
	kind sdk.Entity
	tree *node
}

func (s *Inspector) permissions(ctx context.Context, guildID, channelID, userID snowflake.ID, have loaded) (Breakdown, error) {
	st := s.discord.State()
	var me *node
	if raw, ok := st.Me(); ok {
		n, err := parseTree(raw)
		if err != nil {
			return Breakdown{}, fmt.Errorf("decode current user: %w", err)
		}
		me = n
	}
	meID, _ := snowflake.Parse(me.get("id").scalar())
	if userID == 0 {
		userID = meID
	}
	if userID == 0 {
		return Breakdown{}, errors.New("no user given and not logged in")
	}
	in := permInput{UserID: userID, MeID: meID, MeHasMFA: me.get("mfa_enabled").truthy(), Now: s.now()}
	var notes []string
	if channelID != 0 {
		gid, err := s.gatherChannel(ctx, &in, guildID, channelID, have)
		if err != nil {
			return Breakdown{}, err
		}
		guildID = gid
	}
	if guildID == 0 {
		return Breakdown{}, errors.New("guildId is required")
	}
	in.GuildID = guildID
	guild, err := s.objectOr(ctx, have, sdk.EntityGuild, guildID)
	if err != nil {
		return Breakdown{}, err
	}
	in.OwnerID, _ = snowflake.Parse(guild.get("owner_id").scalar())
	in.MFALevel, _ = strconv.Atoi(guild.get("mfa_level").scalar())
	member, err := s.objectOr(ctx, have, sdk.EntityMember, guildID, userID)
	if err != nil {
		notes = append(notes, "member not available: "+err.Error())
	} else {
		in.Member = parseMember(member)
	}
	notes = append(notes, s.gatherRoles(ctx, &in, guild)...)
	b := computeBreakdown(in)
	b.Notes = notes
	if b.CurrentUser {
		s.compareCached(&b, st)
	}
	return b, nil
}

func (s *Inspector) compareCached(b *Breakdown, st sdk.State) {
	var (
		v  uint64
		ok bool
	)
	if b.ChannelID != 0 {
		v, ok = st.Permissions(b.ChannelID)
	} else {
		v, ok = st.GuildPermissions(b.GuildID)
	}
	if !ok {
		return
	}
	b.Cached = formatBits(v)
	match := b.Cached == b.Value
	b.CachedMatches = &match
}

func (s *Inspector) objectOr(ctx context.Context, have loaded, kind sdk.Entity, ids ...snowflake.ID) (*node, error) {
	if have.kind == kind && (kind == sdk.EntityChannel || s.discord.State().CanViewGuild(ids[0])) {
		return have.tree, nil
	}
	return s.object(ctx, kind, ids...)
}

func (s *Inspector) object(ctx context.Context, kind sdk.Entity, ids ...snowflake.ID) (*node, error) {
	result, err := s.resolve(ctx, InspectArgs{Kind: kind, IDs: ids})
	if err != nil {
		return nil, err
	}
	return inspectObject(result.raw, kind, ids)
}

func (s *Inspector) gatherChannel(ctx context.Context, in *permInput, guildID, channelID snowflake.ID, have loaded) (snowflake.ID, error) {
	ch, err := s.objectOr(ctx, have, sdk.EntityChannel, channelID)
	if err != nil {
		return 0, err
	}
	gid, _ := snowflake.Parse(ch.get("guild_id").scalar())
	if gid == 0 {
		return 0, errors.New("private channels have no permission computation")
	}
	if guildID != 0 && guildID != gid {
		return 0, errors.New("channel does not belong to this server")
	}
	cp := parseChannel(ch)
	if !discord.IsThreadType(cp.Type) {
		in.Channel = cp
		return gid, nil
	}
	if cp.ParentID == 0 || cp.ParentID == channelID {
		return 0, errors.New("thread has no valid parent")
	}
	in.Thread = cp
	parent, err := s.object(ctx, sdk.EntityChannel, cp.ParentID)
	if err != nil {
		return 0, fmt.Errorf("thread parent: %w", err)
	}
	in.Channel = parseChannel(parent)
	if parent.get("guild_id").scalar() != gid.String() || discord.IsThreadType(in.Channel.Type) {
		return 0, errors.New("invalid thread parent for this server")
	}
	return gid, nil
}

func (s *Inspector) gatherRoles(ctx context.Context, in *permInput, guild *node) []string {
	roles := map[snowflake.ID]roleEntry{}
	addRoles(roles, guild.get("roles"))
	want := []snowflake.ID{in.GuildID}
	if in.Member != nil {
		want = append(want, in.Member.Roles...)
	}
	st := s.discord.State()
	var notes []string
	fetched := false
	for _, id := range want {
		if _, ok := roles[id]; ok {
			continue
		}
		if raw, ok := st.Lookup(sdk.EntityRole, in.GuildID, id); ok {
			n, err := inspectObject(raw, sdk.EntityRole, []snowflake.ID{in.GuildID, id})
			if err == nil {
				addRole(roles, n)
				continue
			}
			notes = append(notes, fmt.Sprintf("cached role %s: %v", id, err))
		}
		if fetched {
			continue
		}
		fetched = true
		if err := s.fetchRoles(ctx, in.GuildID, roles); err != nil {
			notes = append(notes, "roles not available: "+err.Error())
		}
	}
	if e, ok := roles[in.GuildID]; ok {
		in.Everyone = &e.roleInfo
	}
	var found []roleEntry
	for _, id := range want[1:] {
		if e, ok := roles[id]; ok {
			found = append(found, e)
		} else {
			in.MissingRoles = append(in.MissingRoles, id)
		}
	}
	slices.SortStableFunc(found, func(a, b roleEntry) int { return cmp.Compare(a.position, b.position) })
	for _, e := range found {
		in.Roles = append(in.Roles, e.roleInfo)
	}
	return notes
}

func (s *Inspector) fetchRoles(ctx context.Context, guildID snowflake.ID, roles map[snowflake.ID]roleEntry) error {
	body, err := s.discord.Request(ctx, "GET", "/guilds/"+guildID.String()+"/roles", nil, nil)
	if err != nil {
		return err
	}
	n, err := parseTree(body)
	if err != nil {
		return fmt.Errorf("decode roles: %w", err)
	}
	addRoles(roles, n)
	return nil
}

type roleEntry struct {
	roleInfo
	position int
}

func addRoles(m map[snowflake.ID]roleEntry, list *node) {
	if list == nil || list.kind != 'a' {
		return
	}
	for _, r := range list.vals {
		addRole(m, r)
	}
}

func addRole(m map[snowflake.ID]roleEntry, r *node) {
	id, err := snowflake.Parse(r.get("id").scalar())
	if err != nil {
		return
	}
	pos, _ := strconv.Atoi(r.get("position").scalar())
	m[id] = roleEntry{roleInfo: roleInfo{ID: id, Name: r.get("name").str(), Permissions: parsePermissions(r.get("permissions"))}, position: pos}
}

func parseMember(n *node) *memberInfo {
	m := &memberInfo{Pending: n.get("pending").truthy()}
	m.Flags, _ = parseBits(json.RawMessage(n.get("flags").scalar()))
	if roles := n.get("roles"); roles != nil {
		for _, r := range roles.vals {
			if id, err := snowflake.Parse(r.scalar()); err == nil {
				m.Roles = append(m.Roles, id)
			}
		}
	}
	if text := n.get("communication_disabled_until").str(); text != "" {
		if t, err := time.Parse(time.RFC3339Nano, text); err == nil {
			m.TimeoutUntil = &t
		}
	}
	return m
}

func parseChannel(n *node) *channelPerms {
	c := &channelPerms{Name: n.get("name").str(), Joined: n.get("member").present()}
	c.ID, _ = snowflake.Parse(n.get("id").scalar())
	c.ParentID, _ = snowflake.Parse(n.get("parent_id").scalar())
	c.Type, _ = strconv.Atoi(n.get("type").scalar())
	c.Flags, _ = parseBits(json.RawMessage(n.get("flags").scalar()))
	c.Locked = n.get("thread_metadata").get("locked").truthy()
	if ows := n.get("permission_overwrites"); ows != nil {
		for _, o := range ows.vals {
			var ow overwrite
			ow.ID, _ = snowflake.Parse(o.get("id").scalar())
			ow.Type, _ = strconv.Atoi(o.get("type").scalar())
			ow.Allow = parsePermissions(o.get("allow"))
			ow.Deny = parsePermissions(o.get("deny"))
			c.Overwrites = append(c.Overwrites, ow)
		}
	}
	return c
}

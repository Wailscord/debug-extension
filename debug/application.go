package debug

import (
	"context"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"strconv"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/snowflake"
)

func currentAssignment(st sdk.State, channel, app snowflake.ID) sdk.ChannelAppBinding {
	room, ok := st.ChannelInfo(channel)
	binding := room.AppBinding()
	if !ok || binding.ChannelID != channel || binding.ApplicationID != app || !st.CanViewGuild(binding.GuildID) {
		return sdk.ChannelAppBinding{}
	}
	var cached sdk.ChannelAppBinding
	raw, ok := st.Lookup(sdk.EntityChannel, channel)
	if !ok || jsonv2.Unmarshal(raw, &cached) != nil || cached != binding {
		return sdk.ChannelAppBinding{}
	}
	return binding
}

func (s *Inspector) application(ctx context.Context, channel, app snowflake.ID) (resolvedObject, error) {
	d := s.discord
	binding := currentAssignment(d.State(), channel, app)
	if binding.GuildID == 0 {
		return resolvedObject{}, fmt.Errorf("application %s not found", app)
	}
	path := "/applications/" + app.String() + "/public"
	raw, err := d.Request(ctx, "GET", path, nil, nil)
	if err != nil || currentAssignment(d.State(), channel, app) != binding || !jsontext.Value(raw).IsValid() {
		return resolvedObject{}, fmt.Errorf("application %s not found", app)
	}
	return resolvedObject{raw: raw, source: "rest", route: path, guild: binding.GuildID}, nil
}

func applicationFields(n *node) (*node, error) {
	mask := "flags_new"
	if !n.get(mask).present() {
		mask = "flags"
	}
	if v := n.get(mask); v.present() {
		bits, err := strconv.ParseUint(v.scalar(), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid application %s", mask)
		}
		v.kind, v.text = 's', strconv.FormatUint(bits, 10)
	}
	return n.projectScalars([]string{"id", "name", mask, "is_discoverable", "max_participants", "is_monetized", "storefront_available"}), nil
}

package debug

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Wailscord/app/sdk"
)

const (
	serviceName          = "debug.inspect"
	settingCaptureEvents = "capture_events"
)

func Start(_ context.Context, h *sdk.Host) error {
	c := &capture{h: h, rec: newRecorder(recorderCapacity)}
	insp := newInspector(h.Discord(), c.rec)
	h.HandleTools(insp.callTool)
	for _, m := range methods {
		h.Handle(m, func(ctx context.Context, args json.RawMessage) (any, error) { return insp.Call(ctx, m, args) })
	}
	if err := c.set(h.Setting(settingCaptureEvents) == true); err != nil {
		return err
	}
	h.OnSettingChange(func(key string, value any) {
		if key != settingCaptureEvents {
			return
		}
		if err := c.set(value == true); err != nil {
			h.Logger().Error("capture events", "err", err)
		}
	})
	return h.Provide(serviceName, insp)
}

type capture struct {
	h    *sdk.Host
	rec  *recorder
	stop []func()
}

func (c *capture) set(on bool) error {
	if on == (c.stop != nil) {
		return nil
	}
	if !on {
		c.end()
		return nil
	}
	c.rec.setEnabled(true)
	for _, s := range []struct {
		topic string
		fn    func(sdk.Event)
	}{{sdk.TopicConnection, c.rec.connection}, {sdk.TopicDispatch + "*", c.rec.record}, {sdk.TopicRequest, c.rec.record}} {
		stop, err := c.h.Subscribe(s.topic, s.fn)
		if err != nil {
			c.end()
			return fmt.Errorf("subscribe to %s: %w", s.topic, err)
		}
		c.stop = append(c.stop, stop)
	}
	return nil
}

func (c *capture) end() {
	for _, stop := range c.stop {
		stop()
	}
	c.stop = nil
	c.rec.setEnabled(false)
}

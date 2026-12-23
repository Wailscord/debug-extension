import { defineExtension, supportsChannelApp, type ContextMenuTarget, type ContextMenuTargets, type ExtensionContext, type Message } from "@wailscord/api";
import { IdIcon } from "@wailscord/api/icons";
import { eventLogSection } from "./EventLog";
import { messageIdChip, profileSection } from "./Inline";
import { Inspector } from "./Inspector";
import { LibraryDetails } from "./LibraryDetails";
import { createSettingsStore, type SettingsStore } from "./settings";
import { TestModeAction } from "./TestMode";
import type { FlagField, InspectKind, RecentResult, Report } from "./types";
import { errorMessage } from "./util";
import "./debug.css";

interface Target {
  kind: InspectKind;
  ids: string[];
  title: string;
  searchHit?: Message;
}

type InspectTarget = Exclude<ContextMenuTarget, "library">;
type Targets = { [T in InspectTarget]: (ctx: ContextMenuTargets[T]) => Target | undefined };

function InspectIcon({ size = 18 }: { size?: number }) {
  return <IdIcon size="custom" width={size} height={size} />;
}

const inspectTargets = ({ data }: ExtensionContext): Targets => ({
  message: ({ message, channel, source }) => {
    if (message.channel_id !== channel.id || !data.canReadHistory(channel.id) || message.state != null) return;
    return { kind: "message", ids: [channel.id, message.id], title: "Message", searchHit: source === "search" ? message : undefined };
  },
  attachment: ({ attachment, channelId, messageId }) =>
    data.canDownload(channelId) ? { kind: "attachment", ids: [channelId, messageId, attachment.id], title: attachment.filename } : undefined,
  user: ({ user, guildId }) =>
    guildId
      ? { kind: "member", ids: [guildId, user.id], title: user.global_name ?? user.username }
      : { kind: "user", ids: [user.id], title: user.global_name ?? user.username },
  channel: ({ channel }) => ({ kind: "channel", ids: [channel.id], title: channel.name ?? "Channel" }),
  guild: ({ guild }) => ({ kind: "guild", ids: [guild.id], title: guild.name }),
  role: ({ role, guildId }) => ({ kind: "role", ids: [guildId, role.id], title: role.name }),
  emoji: ({ emoji, guildId }) =>
    emoji.id ? { kind: "emoji", ids: guildId ? [emoji.id, guildId] : [emoji.id], title: `:${emoji.name ?? ""}:` } : undefined,
  sticker: ({ sticker, guildId }) => ({ kind: "sticker", ids: guildId ? [sticker.id, guildId] : [sticker.id], title: sticker.name }),
  sound: ({ sound }) => ({ kind: "sound", ids: [sound.guild_id, sound.sound_id], title: sound.name }),
  event: ({ event }) => ({ kind: "event", ids: [event.guild_id, event.id], title: event.name }),
  stage: ({ stage }) => ({ kind: "stage", ids: [stage.channel_id, stage.id], title: stage.topic }),
});

function assignedApp({ data }: ExtensionContext, { channel }: ContextMenuTargets["channel"]) {
  const current = data.getChannel(channel.id);
  if (current && current.type === channel.type && supportsChannelApp(current.type) && current.guild_id && current.guild_id === channel.guild_id &&
    current.application_id && current.application_id === channel.application_id && data.canViewChannel(current.id)) {
    return current.application_id;
  }
}

function inspectorOpener(ctx: ExtensionContext, store: SettingsStore) {
  const inspect = (kind: InspectKind, ids: string[]) => {
    const channel = kind === "channel" ? ctx.data.getChannel(ids[0]) : undefined;
    const channelApplication = channel && supportsChannelApp(channel.type) ? channel.application_id : undefined;
    return ctx.backend.call<Report>("inspect", { kind, ids, channelApplication });
  };
  return (target: Target) => {
    const login = ctx.data.getLogin();
    if (!login) return;
    const load = async (kind: InspectKind, ids: string[]) => {
      if (ctx.data.getLogin() !== login) throw new Error("Session changed");
      if (kind !== "member") return inspect(kind, ids);
      try {
        return await inspect(kind, ids);
      } catch (error) {
        if (ctx.data.getLogin() !== login || !ctx.data.canViewGuild(ids[0])) throw error;
        return inspect("user", ids.slice(1));
      }
    };
    const initialTab = store.get().raw_json_default ? "raw" : "overview";
    ctx.ui.openModal((close) => <Inspector {...target} login={login} initialTab={initialTab} load={load} onClose={close} />);
  };
}

const menuLabel = (target: InspectTarget) => target === "sticker" ? "Inspect Sticker" : target === "attachment" ? "Inspect Attachment" : "Inspect";

function addMenus(ctx: ExtensionContext, open: (target: Target) => void) {
  const targets = inspectTargets(ctx);
  const addInspect = <T extends InspectTarget>(target: T) => ctx.ui.addContextMenuItem(target, {
    id: "debug-inspect",
    label: menuLabel(target),
    icon: InspectIcon,
    visible: (context) => targets[target](context) !== undefined,
    onSelect: (context) => {
      const found = targets[target](context);
      if (found) open(found);
    },
  });
  for (const target of Object.keys(targets) as InspectTarget[]) addInspect(target);
  ctx.ui.addContextMenuItem("library", {
    id: "debug-inspect-library",
    label: "Inspect Library Game",
    icon: InspectIcon,
    onSelect: (context) => {
      if (context.isCurrent()) ctx.ui.openModal((close) => <LibraryDetails context={context} close={close} />);
    },
  });
  ctx.ui.addContextMenuItem("channel", {
    id: "debug-inspect-application",
    label: "Inspect Application",
    icon: InspectIcon,
    visible: (context) => assignedApp(ctx, context) !== undefined,
    onSelect: (context) => {
      const appId = assignedApp(ctx, context);
      if (appId) open({ kind: "application", ids: [context.channel.id, appId], title: "Application" });
    },
  });
}

export default defineExtension((ctx) => {
  const store = createSettingsStore(ctx);
  const fail = (action: string) => (error: unknown) => ctx.ui.toast(`${action}: ${errorMessage(error)}`, { kind: "error" });
  const copy = (id: string) => void navigator.clipboard.writeText(id).then(() => ctx.ui.toast("Copied ID", { kind: "success" }), fail("Could not copy"));
  const decodeFlags = (value: number) => ctx.backend.call<FlagField>("flags", { type: "user", value: String(value) });

  addMenus(ctx, inspectorOpener(ctx, store));
  ctx.ui.addSlot("message.decorations", messageIdChip(store, copy), { order: 100 });
  ctx.ui.addSlot("user.profile.sections", profileSection({ store, decodeFlags }), { order: 100 });
  ctx.ui.addSlot("testMode.actions", TestModeAction);
  ctx.ui.addSettingsSection({
    id: "debug",
    label: "Debug",
    component: eventLogSection({
      store,
      recent: (limit, type) => ctx.backend.call<RecentResult>("recent", { limit, type }),
      setCapture: (on) => ctx.settings.set("capture_events", on).catch(fail("Could not change the setting")),
    }),
  });
  return store.dispose;
});

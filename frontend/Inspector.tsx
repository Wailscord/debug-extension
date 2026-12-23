import { useEffect, useState } from "react";
import { Button, Modal, Scroller, Spinner, supportsChannelApp, TabBar, Text, useData, useMessage, useStreamerMode, type Message } from "@wailscord/api";
import { Overview } from "./Overview";
import { FlagsTab, HiddenTab, PermissionsTab, RawTab } from "./Tabs";
import type { InspectKind, Report } from "./types";
import { errorMessage, inspectorSubtitle } from "./util";

const TABS = ["overview", "raw", "flags", "permissions", "hidden"] as const;

export type InspectorTab = (typeof TABS)[number];

function isTab(id: string): id is InspectorTab {
  return (TABS as readonly string[]).includes(id);
}

export interface InspectorProps {
  kind: InspectKind;
  ids: string[];
  title: string;
  login: object;
  searchHit?: Message;
  initialTab: InspectorTab;
  load: (kind: InspectKind, ids: string[]) => Promise<Report>;
  onClose: () => void;
}

type LoadState = { snapshot?: object } & ({ status: "error"; error: string } | { status: "done"; report: Report });

function tabItems(report: Report | undefined) {
  const count = (n: number | undefined) => (n ? ` (${n})` : "");
  return [
    { id: "overview", label: "Overview" },
    { id: "raw", label: "Raw JSON" },
    { id: "flags", label: `Flags${count(report?.flags.length)}` },
    { id: "permissions", label: "Permissions" },
    { id: "hidden", label: `Hidden fields${count(report?.hidden.length)}` },
  ];
}

function TabContent({ tab, report }: { tab: InspectorTab; report: Report }) {
  switch (tab) {
    case "overview":
      return <Overview report={report} />;
    case "raw":
      return <RawTab report={report} />;
    case "flags":
      return <FlagsTab flags={report.flags} />;
    case "permissions":
      return <PermissionsTab report={report} />;
    case "hidden":
      return <HiddenTab report={report} />;
  }
}

export function Inspector(props: InspectorProps) {
  const streaming = useStreamerMode().enabled;
  const current = useData((data) => data.getLogin() === props.login);
  if (!current) return <NoAccess onClose={props.onClose} />;
  if (streaming) {
    return (
      <Modal title="Debug" size="small" onClose={props.onClose}>
        <Text variant="body-md/normal">Turn off Streamer Mode to inspect this {props.kind === "guild" ? "server" : props.kind}.</Text>
      </Modal>
    );
  }
  switch (props.kind) {
    case "event": return <EventInspector {...props} />;
    case "channel": case "application": return <ChannelInspector {...props} />;
    case "stage": return <StageInspector {...props} />;
    case "sound": return <SoundInspector {...props} />;
    case "emoji": case "sticker": return props.ids[1] ? <ExpressionInspector {...props} /> : <InspectorReport {...props} />;
    case "role": return <RoleInspector {...props} />;
    case "guild": case "member": return <GuildInspector {...props} />;
    case "message": return <MessageInspector {...props} />;
    case "attachment": return <AttachmentInspector {...props} />;
    case "user": return <InspectorReport {...props} />;
  }
}

function NoAccess({ onClose }: Pick<InspectorProps, "onClose">) {
  return <Modal title="Debug" size="small" onClose={onClose}><Text>No Access</Text></Modal>;
}

function GuildInspector(props: InspectorProps) {
  const visible = useData((data) => data.canViewGuild(props.ids[0]));
  return visible ? <InspectorReport {...props} /> : <NoAccess onClose={props.onClose} />;
}

function RoleInspector(props: InspectorProps) {
  const [guildId, roleId] = props.ids;
  const role = useData((data) => data.canViewGuild(guildId) ? data.getRole(guildId, roleId) : undefined);
  if (!role) return <NoAccess onClose={props.onClose} />;
  return <InspectorReport {...props} title={role.name} snapshot={role} />;
}

function ChannelInspector(props: InspectorProps) {
  const [channelId, appId] = props.ids;
  const channel = useData((data) => data.canViewChannel(channelId) ? data.getChannel(channelId) : undefined);
  if (!channel) return <NoAccess onClose={props.onClose} />;
  if (props.kind === "application" && (!supportsChannelApp(channel.type) || !channel.guild_id || channel.application_id !== appId)) {
    return <NoAccess onClose={props.onClose} />;
  }
  const binding = `${channel.id}:${channel.type}:${channel.guild_id ?? ""}:${channel.application_id ?? ""}`;
  const title = props.kind === "application" ? `Application in #${channel.name}` : channel.name ?? props.title;
  return <InspectorReport key={binding} {...props} title={title} />;
}

function StageInspector(props: InspectorProps) {
  const stage = useData((data) => data.getStage(props.ids[0], props.ids[1]));
  if (!stage) return <NoAccess onClose={props.onClose} />;
  return <InspectorReport {...props} title={stage.topic} snapshot={stage} />;
}

function SoundInspector(props: InspectorProps) {
  const sound = useData((data) => data.getSound(props.ids[0], props.ids[1]));
  if (!sound) return <NoAccess onClose={props.onClose} />;
  return <InspectorReport {...props} title={sound.name} snapshot={sound} />;
}

function ExpressionInspector(props: InspectorProps) {
  const [id, guildId] = props.ids;
  const expression = useData((data) => {
    if (!data.canViewGuild(guildId)) return;
    if (props.kind === "emoji") return data.getEmojis(guildId).find((item) => item.id === id);
    return data.getStickers(guildId).find((item) => item.id === id && (item.guild_id == null || item.guild_id === guildId));
  });
  if (!expression) return <NoAccess onClose={props.onClose} />;
  const title = props.kind === "emoji" ? `:${expression.name ?? ""}:` : expression.name ?? props.title;
  return <InspectorReport {...props} title={title} snapshot={expression} />;
}

function MessageInspector(props: InspectorProps) {
  const [channelId, messageId] = props.ids;
  const message = useMessage(channelId, messageId, props.searchHit);
  const guildId = message?.guild_id;
  const readable = useData((data) => data.canReadHistory(channelId) && (guildId == null || guildId === data.getChannel(channelId)?.guild_id));
  if (!readable || message?.id !== messageId || message.channel_id !== channelId) return <NoAccess onClose={props.onClose} />;
  return <InspectorReport {...props} snapshot={message} />;
}

function AttachmentInspector(props: InspectorProps) {
  const [channelId, messageId, id] = props.ids;
  const file = useMessage(channelId, messageId)?.attachments.find((item) => item.id === id);
  const readable = useData((data) => data.canDownload(channelId));
  if (!readable || !file) return <NoAccess onClose={props.onClose} />;
  return <InspectorReport key={`${file.flags ?? 0}:${file.filename}:${file.url}`} {...props} title={file.filename} snapshot={file} />;
}

function EventInspector(props: InspectorProps) {
  const event = useData((data) => data.getEvent(props.ids[0], props.ids[1]));
  if (!event) return <NoAccess onClose={props.onClose} />;
  return <InspectorReport key={event.channel_id ?? "external"} {...props} title={event.name} />;
}

function InspectorReport({ kind, ids, title, initialTab, load, onClose, snapshot }: InspectorProps & { snapshot?: object }) {
  const [tab, setTab] = useState<InspectorTab>(initialTab);
  const [loaded, setLoaded] = useState<LoadState>();
  const state = loaded?.snapshot === snapshot ? loaded : undefined;
  const idKey = ids.join("/");

  useEffect(() => {
    let live = true;
    setLoaded(undefined);
    load(kind, idKey.split("/")).then(
      (report) => live && setLoaded({ status: "done", report, snapshot }),
      (err: unknown) => live && setLoaded({ status: "error", error: errorMessage(err), snapshot }),
    );
    return () => {
      live = false;
    };
  }, [kind, idKey, load, snapshot]);

  const report = state?.status === "done" ? state.report : undefined;
  const app = kind === "application" ? report?.raw : undefined;
  const appName = app && typeof app === "object" && "name" in app && typeof app.name === "string" ? app.name : undefined;
  return (
    <Modal
      title={appName || title}
      subtitle={inspectorSubtitle(report ?? { kind, ids })}
      size="large"
      onClose={onClose}
      footer={
        <Button variant="brand" onClick={onClose}>
          Done
        </Button>
      }
    >
      <div className="debugInspector">
        <TabBar className="debugTabs" items={tabItems(report)} selected={tab} onSelect={(id: string) => isTab(id) && setTab(id)} />
        <Scroller type="thin" className="debugInspectorBody">
          {!state && (
            <div className="debugCenter">
              <Spinner />
            </div>
          )}
          {state?.status === "error" && (
            <div className="debugCenter">
              <Text variant="body-md/semibold">Could not inspect this {kind === "guild" ? "server" : kind}</Text>
              <Text variant="body-sm/normal" color="text-feedback-critical">{state.error}</Text>
            </div>
          )}
          {report && <TabContent tab={tab} report={report} />}
        </Scroller>
      </div>
    </Modal>
  );
}

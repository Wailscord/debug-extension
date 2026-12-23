import { type ReactNode, useEffect, useState } from "react";
import { CopyButton, formatDate, formatElapsed, Text, Tooltip, useStreamerMode, type MessageContext, type UserContext } from "@wailscord/api";
import { type SettingsStore, useSettings } from "./settings";
import type { FlagField } from "./types";
import { decodeSnowflake, errorMessage, formatAge } from "./util";

export function IdChip({
  id,
  store,
  onCopy,
}: {
  id: string;
  store: SettingsStore;
  onCopy: (text: string) => void;
}) {
  const settings = useSettings(store);
  const hidden = useStreamerMode().hidePersonalInformation;
  if (!settings.inline_ids || hidden) return null;
  const sf = decodeSnowflake(id);
  if (sf === undefined) return null;
  return (
    <Tooltip text={`${formatDate(sf.unixMs, "dddd, LL LTS")}, ${formatElapsed(sf.unixMs)}`} position="top">
      <button type="button" className="debugIdChip" onClick={() => onCopy(id)} aria-label={`Copy ID ${id}`}>
        {id}
      </button>
    </Tooltip>
  );
}

export function messageIdChip(store: SettingsStore, onCopy: (text: string) => void) {
  return function MessageIdChip({ message }: MessageContext) {
    return <IdChip id={message.id} store={store} onCopy={onCopy} />;
  };
}

function ProfileRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="debugProfileRow">
      <Text variant="body-xs/semibold" color="text-strong">{label}</Text>
      <div className="debugProfileValue">{children}</div>
    </div>
  );
}

function useUserFlags(value: number, decode: (value: number) => Promise<FlagField>) {
  const [state, setState] = useState<{ flags?: FlagField; error?: string }>({});
  useEffect(() => {
    let live = true;
    decode(value).then(
      (flags) => live && setState({ flags }),
      (err: unknown) => live && setState({ error: errorMessage(err) }),
    );
    return () => {
      live = false;
    };
  }, [value, decode]);
  return state;
}

export interface ProfileDeps {
  store: SettingsStore;
  decodeFlags: (value: number) => Promise<FlagField>;
}

export function profileSection({ store, decodeFlags }: ProfileDeps) {
  return function DebugProfileSection({ user }: UserContext) {
    const settings = useSettings(store);
    const hidden = useStreamerMode().hidePersonalInformation;
    if (!settings.inline_ids || hidden) return null;
    return <ProfileFlags user={user} decodeFlags={decodeFlags} />;
  };
}

function ProfileFlags({ user, decodeFlags }: UserContext & Pick<ProfileDeps, "decodeFlags">) {
  const flagValue = user.public_flags ?? user.flags ?? 0;
  const { flags, error } = useUserFlags(flagValue, decodeFlags);
  const sf = decodeSnowflake(user.id);
  if (sf === undefined) return null;
  return (
    <section className="debugProfile">
      <ProfileRow label="User ID">
        <code className="debugCode">{user.id}</code>
        <CopyButton text={user.id} />
      </ProfileRow>
      <ProfileRow label="Account created">
        <Tooltip text={formatDate(sf.unixMs, "dddd, LL LTS")} position="top">
          <span>{formatDate(sf.unixMs, "L LT")}</span>
        </Tooltip>
        <span className="debugMuted">{formatAge(Date.now() - sf.unixMs)} old</span>
      </ProfileRow>
      <ProfileRow label={`Flags ${flagValue}`}>
        {error && <span className="debugError">{error}</span>}
        {flags?.flags.length === 0 && <span className="debugMuted">None</span>}
        <span className="debugNames">
          {flags?.flags.map((f) => (
            <Tooltip key={f.bit} text={`1 << ${f.bit}`} position="top">
              <span className="debugPerm debugPerm-plain">{f.label ?? f.name}</span>
            </Tooltip>
          ))}
        </span>
      </ProfileRow>
    </section>
  );
}

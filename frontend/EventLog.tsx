import { memo, useCallback, useEffect, useRef, useState } from "react";
import { Button, formatDate, FormItem, FormSection, getLocale, Heading, Switch, Text, TextInput, useStreamerMode } from "@wailscord/api";
import { JsonTree } from "./JsonTree";
import type { RecentEntry, RecentResult } from "./types";
import { type SettingsStore, useSettings } from "./settings";
import { errorMessage } from "./util";

const POLL_MS = 2000;
const PAGE = 200;

export interface EventLogDeps {
  store: SettingsStore;
  recent: (limit: number, type: string) => Promise<RecentResult>;
  setCapture: (on: boolean) => Promise<void>;
}

const EntryRow = memo(function EntryRow({ entry }: { entry: RecentEntry }) {
  const [open, setOpen] = useState(false);
  return (
    <li className="debugLogEntry">
      <button type="button" className="debugLogHead" onClick={() => setOpen(!open)} aria-expanded={open}>
        <span className="debugLogTime">{formatDate(entry.at, "LTS")}</span>
        <span className={`debugTag debugLogKind-${entry.kind}`}>{entry.kind === "request" ? "REST" : "GW"}</span>
        <span className="debugLogType">{entry.type || "unknown"}</span>
        {entry.gatewaySeq !== undefined && <span className="debugMuted">s={entry.gatewaySeq}</span>}
        <span className="debugMuted debugLogSize">{entry.size.toLocaleString(getLocale())} B</span>
      </button>
      {open && (
        <div className="debugLogBody">
          {entry.error && <Text variant="body-sm/normal" color="text-feedback-critical">{entry.error}</Text>}
          {entry.truncated ? (
            <Text variant="body-sm/normal" color="text-muted">Payload too large to keep</Text>
          ) : (
            <JsonTree value={entry.payload ?? null} expandDepth={1} />
          )}
        </div>
      )}
    </li>
  );
}, (previous, next) => previous.entry.seq === next.entry.seq);

function EndOfPage({ onReach }: { onReach: () => void }) {
  const ref = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (!ref.current) return;
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) onReach();
    });
    observer.observe(ref.current);
    return () => observer.disconnect();
  }, [onReach]);
  return <li ref={ref} className="debugLogEnd" aria-hidden />;
}

function CaptureLog({ recent }: Pick<EventLogDeps, "recent">) {
  const [filter, setFilter] = useState("");
  const [limit, setLimit] = useState(PAGE);
  const [paused, setPaused] = useState(false);
  const [revision, setRevision] = useState(0);
  const [result, setResult] = useState<RecentResult>();
  const [error, setError] = useState<string>();
  useEffect(() => {
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      try {
        const response = await recent(limit, filter.trim());
        if (!active) return;
        setResult(response);
        setError(undefined);
      } catch (err) {
        if (active) setError(errorMessage(err));
      }
      if (active && !paused) timer = setTimeout(refresh, POLL_MS);
    }
    void refresh();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [recent, filter, limit, paused, revision]);

  const showMore = useCallback(() => setLimit((shown) => shown + PAGE), []);
  const changeFilter = (value: string) => {
    setFilter(value);
    setLimit(PAGE);
  };

  return <>
    <div className="debugLogToolbar">
      <TextInput aria-label="Filter events" value={filter} onChange={changeFilter} placeholder="MESSAGE_CREATE, request or a route" />
      <Button variant="secondary" size="small" onClick={() => setPaused(!paused)}>
        {paused ? "Resume" : "Pause"}
      </Button>
      <Button variant="secondary" size="small" onClick={() => setRevision((n) => n + 1)}>
        Refresh
      </Button>
    </div>
    {error && <Text variant="body-sm/normal" color="text-feedback-critical">{error}</Text>}
    {result && (
      <ul className="debugLog">
        {result.entries.length === 0 && (
          <li className="debugEmpty">
            <Text variant="body-sm/normal" color="text-muted">Nothing captured yet</Text>
          </li>
        )}
        {result.entries.map((e) => <EntryRow key={e.seq} entry={e} />)}
        {result.entries.length >= limit && limit < result.capacity && <EndOfPage key={limit} onReach={showMore} />}
      </ul>
    )}
  </>;
}

export function eventLogSection({ store, recent, setCapture }: EventLogDeps) {
  return function DebugSettingsSection() {
    const settings = useSettings(store);
    const streaming = useStreamerMode().enabled;
    return (
      <div className="debugSettings">
        <Heading variant="heading-lg/semibold">Debug</Heading>
        <FormSection title="Event log">
          <FormItem
            title="Capture events"
            description="The last 1,000 events can include private messages. Turn capture off to clear the log."
          >
            <Switch aria-label="Capture events" checked={settings.capture_events} onChange={(on) => void setCapture(on)} />
          </FormItem>
          {settings.capture_events && (streaming ? (
            <Text variant="body-sm/normal" color="text-subtle">Streamer Mode hides the log. Capture is still on.</Text>
          ) : <CaptureLog recent={recent} />)}
        </FormSection>
      </div>
    );
  };
}

import { CopyButton, formatDate, Text, Tooltip } from "@wailscord/api";
import { JsonTree } from "./JsonTree";
import type { Breakdown, FlagField, PermissionField, PermStep, Report } from "./types";

function Empty({ title, body }: { title: string; body: string }) {
  return (
    <div className="debugEmpty">
      <Text variant="body-md/semibold">{title}</Text>
      <Text variant="body-sm/normal" color="text-muted">{body}</Text>
    </div>
  );
}

export function RawTab({ report }: { report: Report }) {
  return (
    <div className="debugTab">
      <div className="debugRawHeader">
        <Text variant="body-xs/semibold" color="text-muted" className="debugEyebrow">
          {report.kind} {report.ids.join(" / ")}
        </Text>
        <CopyButton text={JSON.stringify(report.raw, null, 2)} />
      </div>
      <JsonTree value={report.raw} />
    </div>
  );
}

function FlagCard({ field }: { field: FlagField }) {
  return (
    <section className="debugSection">
      <div className="debugFlagHeader">
        <span className="debugPath">{field.path}</span>
        <span className="debugTag">{field.table}</span>
        <code className="debugCode debugFlagValue">{field.value}</code>
      </div>
      {field.flags.length === 0 && !field.unknown ? (
        <Text variant="body-sm/normal" color="text-muted">No bits set</Text>
      ) : (
        <ul className="debugFlagList">
          {field.flags.map((f) => (
            <li key={f.bit} className="debugFlag">
              <span className="debugBit">1 &lt;&lt; {f.bit}</span>
              <span className="debugFlagName">{f.name}</span>
              {f.label && <span className="debugFlagLabel">{f.label}</span>}
              {f.source === "docs" && (
                <Tooltip text="Named by docs.discord.food, the client does not define this bit" position="top">
                  <span className="debugTag debugTagMuted">docs</span>
                </Tooltip>
              )}
            </li>
          ))}
          {field.unknown && (
            <li className="debugFlag debugFlagUnknown">
              <span className="debugFlagName">Unknown bits</span>
              <code className="debugCode">{field.unknown}</code>
            </li>
          )}
        </ul>
      )}
    </section>
  );
}

export function FlagsTab({ flags }: { flags: FlagField[] }) {
  if (flags.length === 0) return <Empty title="No bit fields" body="This object has no flag fields." />;
  return (
    <div className="debugTab">
      {flags.map((f) => (
        <FlagCard key={f.path} field={f} />
      ))}
    </div>
  );
}

function Names({ names, kind }: { names: string[]; kind: "granted" | "removed" | "plain" }) {
  if (names.length === 0) return null;
  return (
    <span className="debugNames">
      {names.map((n) => (
        <span key={n} className={`debugPerm debugPerm-${kind}`}>
          {n}
        </span>
      ))}
    </span>
  );
}

function StepRow({ step }: { step: PermStep }) {
  return (
    <tr>
      <td className="debugStepLabel">
        {step.label}
        {(step.allow !== undefined || step.deny !== undefined) && (
          <div className="debugMuted debugStepBits">
            allow {step.allow ?? "0"} deny {step.deny ?? "0"}
          </div>
        )}
      </td>
      <td>
        <Names names={step.granted} kind="granted" />
        <Names names={step.removed} kind="removed" />
        {step.granted.length === 0 && step.removed.length === 0 && <span className="debugMuted">No change</span>}
      </td>
      <td>
        <code className="debugCode">{step.result}</code>
      </td>
    </tr>
  );
}

function badges(b: Breakdown): string[] {
  const out: string[] = [];
  if (b.owner) out.push("Server owner");
  if (b.administrator) out.push("Administrator");
  if (b.timedOut) out.push(b.timeoutUntil ? `Timed out until ${formatDate(b.timeoutUntil, "L LT")}` : "Timed out");
  if (b.quarantined) out.push("Quarantined");
  if (b.pending) out.push("Screening pending");
  if (b.guest) out.push("Guest");
  if (b.mfaRequired) out.push("2FA required, moderation removed");
  if (!b.memberCached) out.push("Member not cached");
  return out;
}

function BreakdownView({ b }: { b: Breakdown }) {
  return (
    <>
      <section className="debugSection">
        <Text variant="body-xs/semibold" color="text-muted" className="debugEyebrow">
          {b.channelId ? "Channel permissions" : "Server permissions"} of {b.currentUser ? "you" : `<@${b.userId}>`}
        </Text>
        <div className="debugBadges">
          {badges(b).map((t) => (
            <span key={t} className="debugTag">
              {t}
            </span>
          ))}
          {b.cachedMatches !== undefined && (
            <Tooltip text={`Session state computed ${b.cached ?? ""}`} position="top">
              <span className={b.cachedMatches ? "debugTag debugTagPositive" : "debugTag debugTagCritical"}>
                {b.cachedMatches ? "Matches session state" : "Differs from session state"}
              </span>
            </Tooltip>
          )}
        </div>
        {b.notes?.map((n) => (
          <Text key={n} variant="body-sm/normal" color="text-muted">{n}</Text>
        ))}
        <table className="debugTable debugSteps">
          <thead>
            <tr>
              <th>Step</th>
              <th>Effect</th>
              <th>Result</th>
            </tr>
          </thead>
          <tbody>
            {b.steps.map((s, i) => (
              <StepRow key={`${s.kind}-${i}`} step={s} />
            ))}
          </tbody>
        </table>
      </section>
      <section className="debugSection">
        <Text variant="body-xs/semibold" color="text-muted" className="debugEyebrow">Result</Text>
        <table className="debugTable debugPermTable">
          <tbody>
            {b.rows.map((r) => (
              <tr key={r.bit} className={r.allowed ? "debugRowAllowed" : "debugRowDenied"}>
                <td>
                  <span className="debugDot" />
                  {r.name}
                </td>
                <td className="debugMuted">{r.decidedBy ?? ""}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  );
}

function PermissionFields({ fields }: { fields: PermissionField[] }) {
  if (fields.length === 0) return null;
  return (
    <section className="debugSection">
      <Text variant="body-xs/semibold" color="text-muted" className="debugEyebrow">Permission fields</Text>
      <table className="debugTable debugPermFields">
        <tbody>
          {fields.map((f) => (
            <tr key={f.path}>
              <td className="debugPath">{f.path}</td>
              <td>
                <code className="debugCode">{f.value}</code>
              </td>
              <td>
                <Names names={f.names} kind="plain" />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

export function PermissionsTab({ report }: { report: Report }) {
  const empty = report.computed === undefined && report.permissions.length === 0 && !report.computedError;
  if (empty) return <Empty title="No permissions" body="Nothing in this object carries permissions." />;
  return (
    <div className="debugTab">
      {report.computedError && (
        <Text variant="body-sm/normal" color="text-feedback-critical">{report.computedError}</Text>
      )}
      {report.computed && <BreakdownView b={report.computed} />}
      <PermissionFields fields={report.permissions} />
    </div>
  );
}

export function HiddenTab({ report }: { report: Report }) {
  if (report.hidden.length === 0) return <Empty title="Nothing hidden" body="The client shows every field of this object." />;
  return (
    <div className="debugTab">
      <table className="debugTable debugHidden">
        <tbody>
          {report.hidden.map((h) => (
            <tr key={h.field}>
              <td className="debugPath">{h.field}</td>
              <td className="debugMuted">{h.type}</td>
              <td className="debugHiddenValue">
                {h.value !== null && typeof h.value === "object" ? (
                  <JsonTree value={h.value} expandDepth={0} />
                ) : (
                  <code className="debugCode">{JSON.stringify(h.value)}</code>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

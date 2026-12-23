import { useState } from "react";
import { formatDate, formatElapsed, Tooltip } from "@wailscord/api";
import { ChevronSmallDownIcon, ChevronSmallRightIcon } from "@wailscord/api/icons";
import { decodeSnowflake } from "./util";

interface NodeProps {
  name?: string;
  value: unknown;
  depth: number;
  expandDepth: number;
  last: boolean;
}

function asSnowflake(value: string) {
  if (value.length < 17 || value.length > 20) return undefined;
  const sf = decodeSnowflake(value);
  return sf !== undefined && sf.unixMs <= Date.now() + 86_400_000 ? sf : undefined;
}

function Scalar({ value }: { value: unknown }) {
  if (value === null) return <span className="debugJsonNull">null</span>;
  switch (typeof value) {
    case "string": {
      const sf = asSnowflake(value);
      const text = <span className="debugJsonString">{JSON.stringify(value)}</span>;
      if (sf === undefined) return text;
      return (
        <Tooltip text={`${formatDate(sf.unixMs, "L LT")}, ${formatElapsed(sf.unixMs)}`} position="top">
          <span className="debugJsonString debugJsonId">{JSON.stringify(value)}</span>
        </Tooltip>
      );
    }
    case "number":
      return <span className="debugJsonNumber">{String(value)}</span>;
    case "boolean":
      return <span className="debugJsonBoolean">{String(value)}</span>;
    default:
      return <span className="debugJsonNull">{String(value)}</span>;
  }
}

function Key({ name }: { name?: string }) {
  if (name === undefined) return null;
  return (
    <>
      <span className="debugJsonKey">{JSON.stringify(name)}</span>
      <span className="debugJsonPunct">: </span>
    </>
  );
}

function JsonNode({ name, value, depth, expandDepth, last }: NodeProps) {
  const [open, setOpen] = useState(depth < expandDepth);
  const comma = last ? null : <span className="debugJsonPunct">,</span>;
  if (value === null || typeof value !== "object") {
    return (
      <div className="debugJsonLine">
        <Key name={name} />
        <Scalar value={value} />
        {comma}
      </div>
    );
  }
  const isArray = Array.isArray(value);
  const entries: [string, unknown][] = isArray ? value.map((v, i) => [String(i), v]) : Object.entries(value);
  const [openBr, closeBr] = isArray ? ["[", "]"] : ["{", "}"];
  if (entries.length === 0) {
    return (
      <div className="debugJsonLine">
        <Key name={name} />
        <span className="debugJsonPunct">{openBr + closeBr}</span>
        {comma}
      </div>
    );
  }
  const Chevron = open ? ChevronSmallDownIcon : ChevronSmallRightIcon;
  return (
    <div className="debugJsonNode">
      <button type="button" className="debugJsonToggle" onClick={() => setOpen(!open)} aria-expanded={open}>
        <Chevron size="custom" width={14} height={14} className="debugJsonChevron" />
        <Key name={name} />
        <span className="debugJsonPunct">{openBr}</span>
        {!open && (
          <>
            <span className="debugJsonSummary">{isArray ? `${entries.length} items` : `${entries.length} keys`}</span>
            <span className="debugJsonPunct">{closeBr}</span>
            {comma}
          </>
        )}
      </button>
      {open && (
        <>
          <div className="debugJsonChildren">
            {entries.map(([k, v], i) => (
              <JsonNode
                key={k}
                name={isArray ? undefined : k}
                value={v}
                depth={depth + 1}
                expandDepth={expandDepth}
                last={i === entries.length - 1}
              />
            ))}
          </div>
          <div className="debugJsonLine">
            <span className="debugJsonPunct">{closeBr}</span>
            {comma}
          </div>
        </>
      )}
    </div>
  );
}

export function JsonTree({ value, expandDepth = 2 }: { value: unknown; expandDepth?: number }) {
  return (
    <div className="debugJson">
      <JsonNode value={value} depth={0} expandDepth={expandDepth} last />
    </div>
  );
}

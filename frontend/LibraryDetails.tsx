import { useLayoutEffect } from "react";
import { Modal, useData, useDeadline, useStreamerMode, type LibraryContext } from "@wailscord/api";
import { libraryFacts } from "./libraryFacts";
import { Facts, Timeline } from "./Overview";
import { decodeSnowflake } from "./util";

export function LibraryDetails({ context, close }: { context: LibraryContext; close: () => void }) {
  useStreamerMode();
  const details = useData(() => context.details());
  useDeadline(details?.changesAt ?? Infinity);
  const expired = !details;
  useLayoutEffect(() => { if (expired) close(); }, [expired, close]);
  if (!details) return null;
  const sf = decodeSnowflake(context.applicationId);
  return <Modal title={details.name} subtitle="Library application" onClose={close}>
    <div className="debugTab">
      {sf && <Timeline sf={sf} />}
      <Facts facts={libraryFacts(context, details)} />
    </div>
  </Modal>;
}

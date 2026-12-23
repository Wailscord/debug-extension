import { useState } from "react";
import { Modal, Tooltip, type SlotProps, type TestModeApplication } from "@wailscord/api";
import { IdIcon } from "@wailscord/api/icons";
import { Facts, Timeline } from "./Overview";
import { testModeFacts } from "./testModeFacts";
import { decodeSnowflake } from "./util";

function TestModeDetails({ application, close }: { application: TestModeApplication; close: () => void }) {
  const sf = decodeSnowflake(application.id);
  return <Modal title={application.name} subtitle="Application Test Mode" onClose={close}>
    <div className="debugTab">
      {sf && <Timeline sf={sf} />}
      <Facts facts={testModeFacts(application)} />
    </div>
  </Modal>;
}

export function TestModeAction({ application }: SlotProps["testMode.actions"]) {
  const [open, setOpen] = useState(false);
  return <>
    <Tooltip text="Inspect Test Mode" position="bottom">
      <button type="button" className="debugNoticeAction" aria-label="Inspect Test Mode" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        <IdIcon size="xs" />
      </button>
    </Tooltip>
    {open && <TestModeDetails application={application} close={() => setOpen(false)} />}
  </>;
}

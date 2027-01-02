import type { ReactNode } from "react";
import { createBox, recreateBox, removeBox, stopBox } from "../lib/boxWork";
import { wantedImage, type ProjectBox } from "../lib/boxes";
import { C } from "../lib/configuration";
import { S } from "../lib/store";
import { useWorkingRuns, workInBox } from "../lib/workingRuns";
import { ConfirmDialog, DialogList } from "../ui/ConfirmDialog";
import { workingRunLinks } from "../run/WorkingRuns";
import { RunLink } from "../ui/RunLink";
import { Note, ReadError, Waiting } from "../ui/States";
import { MonoValue } from "../ui/Values";
import { waitingImage, type AskedBox } from "./BoxActions";

export type BoxAct = "create" | "stop" | "recreate" | "remove" | "removeAll";

type Question = {
  title: string;
  confirm: string;
  lost: string[];
  stays: string[];
  destructive?: boolean;
  tick?: string;
  run: (row: ProjectBox) => Promise<void>;
};

const CONTENTS = "Everything installed or written in the box outside its home directory and the project's folder";
const HOME = "Files in its home directory";
const FOLDER = "The project's folder";

/** Names exactly what each act destroys and what it leaves; the project's folder is always left. */
export function questionOf(act: BoxAct, { name, image }: Pick<ProjectBox, "name" | "image">, imageWaits: boolean): Question {
  const box = image ? `the box of ${name} for ${image}` : `the box of ${name}`;
  switch (act) {
    case "create":
      return { title: `Create ${box}?`, confirm: "Create box", lost: [], stays: [], run: createBox };
    case "stop":
      return {
        title: `Stop ${box}?`,
        confirm: "Stop box",
        lost: [],
        stays: ["Everything installed or written in the box", FOLDER],
        destructive: true,
        run: stopBox,
      };
    case "recreate":
      return {
        title: `Recreate ${box}?`,
        confirm: imageWaits ? "Recreate from the old image" : "Recreate box",
        lost: [CONTENTS],
        stays: [HOME, FOLDER],
        run: recreateBox,
      };
    case "remove":
      return {
        title: `Remove ${box}?`,
        confirm: "Remove box",
        lost: [CONTENTS],
        stays: [`${HOME}, for the project's next box`, FOLDER],
        destructive: true,
        run: (row) => removeBox(row, false),
      };
    case "removeAll":
      return {
        title: `Remove ${box} with its home files?`,
        confirm: "Remove box and home files",
        lost: [CONTENTS, "All files in its home directory: caches, tools, shell history, logins"],
        stays: [FOLDER],
        destructive: true,
        tick: `Delete the home files of ${name} for good`,
        run: (row) => removeBox(row, true),
      };
  }
}

function OldImageNote({ used }: { used: string }) {
  return (
    <Note tone="busy">
      A new image, <MonoValue image>{C.value?.saved?.defaultBoxImage ?? ""}</MonoValue>, waits for the restart. A box made now still comes from{" "}
      <MonoValue image>{used}</MonoValue>. Restart the server first to get the new one.
    </Note>
  );
}

type Props = {
  asked: AskedBox;
  defaultBoxImage: string;
  readError?: string;
  onClose: () => void;
};

export function BoxDialog(props: Props) {
  return props.asked.act === "create" ? boxDialog(props) : <BoxWorkDialog {...props} />;
}

function BoxWorkDialog(props: Props) {
  const work = useWorkingRuns(props.asked.row.workDir);
  return boxDialog(props, work);
}

function boxDialog({ asked, defaultBoxImage, readError, onClose }: Props, work?: ReturnType<typeof useWorkingRuns>) {
  const { act, row } = asked;
  const waiting = !row.image && waitingImage();
  const makesBox = act === "create" || act === "recreate";
  const { run, lost, stays, ...question } = questionOf(act, row, waiting);
  const atWork = work && workInBox(work, row.workDir, row.image);
  const working = !!atWork && (atWork.sessions.length > 0 || atWork.runs.length > 0);
  const refused = working && act !== "stop";
  const workList = working ? (
    <DialogList label={refused ? "At work" : "Ends now"} items={[
      ...atWork.sessions.map((run) => <RunLink run={run} onFollow={onClose} />),
      ...workingRunLinks(atWork.runs, onClose),
    ]} />
  ) : null;
  let body: ReactNode = (
    <>
      <div>{row.workDir}</div>
      {makesBox && waiting ? <OldImageNote used={defaultBoxImage} /> : null}
      {act === "recreate" && !waiting ? <DialogList label="New image" items={[<MonoValue image>{wantedImage(row, defaultBoxImage)}</MonoValue>]} /> : null}
      {act === "stop" ? workList : null}
      {act === "stop" && working ? <div>This work does not continue by itself.</div> : null}
      {lost.length ? <DialogList label="Lost" strong items={lost} /> : null}
      {stays.length ? <DialogList label="Stays" items={stays} /> : null}
      {act === "stop" ? <div>The box starts again when an agent or a command needs it.</div> : null}
    </>
  );
  if (refused) {
    body = (
      <>
        <div>Something is working in this box. Stop it first.</div>
        {workList}
      </>
    );
  }
  return (
    <ConfirmDialog
      opened
      {...question}
      tick={refused ? undefined : question.tick}
      blocked={refused || work?.pending || !!work?.error || !!readError}
      onConfirm={() => {
        void run(row);
        onClose();
      }}
      onClose={onClose}
    >
      {readError ? <div>{S.error ? "The server does not answer" : "Boxes could not be read"}. Wait for a fresh read before changing this box.</div> : null}
      {work?.error ? <ReadError onRetry={work.retry}>Cannot read what is working in this box: {work.error}</ReadError>
        : work?.pending ? <Waiting text="Checking what is working in this box…" /> : null}
      {body}
    </ConfirmDialog>
  );
}

import type { ReactNode } from "react";
import { createBox, recreateBox, removeBox } from "../lib/boxWork";
import { listRuns } from "../lib/runs";
import { ConfirmDialog, DialogList } from "../ui/ConfirmDialog";
import { RunLink } from "../ui/RunLink";
import { Note } from "../ui/States";
import { MonoValue } from "../ui/Values";
import { waitingImage, type AskedBox } from "./BoxActions";

export type BoxAct = "create" | "recreate" | "remove" | "removeAll";

type Question = {
  title: string;
  confirm: string;
  lost: string[];
  stays: string[];
  destructive?: boolean;
  tick?: string;
  run: (workDir: string) => Promise<void>;
};

const PACKAGES = "Packages installed in the box";
const HOME = "Files in its home directory";
const FOLDER = "The project's folder";

/** Names exactly what each act destroys and what it leaves; the project's folder is always left. */
export function questionOf(act: BoxAct, name: string, imageWaits: boolean): Question {
  switch (act) {
    case "create":
      return { title: `Create the box of ${name}?`, confirm: "Create box", lost: [], stays: [], run: createBox };
    case "recreate":
      return {
        title: `Recreate the box of ${name}?`,
        confirm: imageWaits ? "Recreate from the old image" : "Recreate box",
        lost: [PACKAGES],
        stays: [HOME, FOLDER],
        run: recreateBox,
      };
    case "remove":
      return {
        title: `Remove the box of ${name}?`,
        confirm: "Remove box",
        lost: [PACKAGES],
        stays: [`${HOME}, for the project's next box`, FOLDER],
        destructive: true,
        run: (workDir) => removeBox(workDir, false),
      };
    case "removeAll":
      return {
        title: `Remove the box of ${name} with its home files?`,
        confirm: "Remove box and home files",
        lost: [PACKAGES, "All files in its home directory: caches, tools, shell history, logins"],
        stays: [FOLDER],
        destructive: true,
        tick: `Delete the home files of ${name} for good`,
        run: (workDir) => removeBox(workDir, true),
      };
  }
}

function OldImageNote({ waiting, used }: { waiting: string; used: string }) {
  return (
    <Note tone="busy">
      A new image, <MonoValue>{waiting}</MonoValue>, waits for the restart. A box made now still comes from{" "}
      <MonoValue>{used}</MonoValue>. Restart the server first to get the new one.
    </Note>
  );
}

export function BoxDialog({ asked, newBoxImage, readError, onClose }: { asked: AskedBox; newBoxImage: string; readError?: string; onClose: () => void }) {
  const { act, row } = asked;
  const waiting = waitingImage(newBoxImage);
  const makesBox = act === "create" || act === "recreate";
  const { run, lost, stays, ...question } = questionOf(act, row.name, !!waiting);
  const working = act === "create" ? [] : listRuns([], "working", row.workDir);
  let body: ReactNode = (
    <>
      <div>{row.workDir}</div>
      {makesBox && waiting ? <OldImageNote waiting={waiting} used={newBoxImage} /> : null}
      {act === "recreate" && !waiting ? <DialogList label="New image" items={[<MonoValue>{newBoxImage}</MonoValue>]} /> : null}
      {lost.length ? <DialogList label="Lost" strong items={lost} /> : null}
      {stays.length ? <DialogList label="Stays" items={stays} /> : null}
    </>
  );
  if (working.length) {
    body = (
      <>
        <div>Something is working in this box. Stop it first.</div>
        <DialogList label="At work" items={working.map((run) => <RunLink run={run} onFollow={onClose} />)} />
      </>
    );
  }
  return (
    <ConfirmDialog
      opened
      {...question}
      tick={working.length ? undefined : question.tick}
      blocked={working.length > 0 || !!readError}
      onConfirm={() => {
        void run(row.workDir);
        onClose();
      }}
      onClose={onClose}
    >
      {readError ? <div>Docker does not answer. Wait for a fresh read before changing this box.</div> : null}
      {body}
    </ConfirmDialog>
  );
}

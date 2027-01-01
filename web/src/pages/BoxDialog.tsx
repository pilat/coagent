import type { ReactNode } from "react";
import { createBox, recreateBox, removeBox } from "../lib/boxWork";
import { wantedImage, type ProjectBox } from "../lib/boxes";
import { C } from "../lib/configuration";
import { listedSessions } from "../lib/sessionRows";
import { S } from "../lib/store";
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

export function BoxDialog({ asked, defaultBoxImage, readError, onClose }: Props) {
  const { act, row } = asked;
  const waiting = !row.image && waitingImage();
  const makesBox = act === "create" || act === "recreate";
  const { run, lost, stays, ...question } = questionOf(act, row, waiting);
  // Sessions work in the box for the default image; the server refuses for a run that works in another.
  const working = act === "create" || row.image ? [] : listedSessions([], "working", row.workDir);
  let body: ReactNode = (
    <>
      <div>{row.workDir}</div>
      {makesBox && waiting ? <OldImageNote used={defaultBoxImage} /> : null}
      {act === "recreate" && !waiting ? <DialogList label="New image" items={[<MonoValue image>{wantedImage(row, defaultBoxImage)}</MonoValue>]} /> : null}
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
        void run(row);
        onClose();
      }}
      onClose={onClose}
    >
      {readError ? <div>{S.error ? "The server does not answer" : "Boxes could not be read"}. Wait for a fresh read before changing this box.</div> : null}
      {body}
    </ConfirmDialog>
  );
}

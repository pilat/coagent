import type { SSHName } from "../gen/coagent/v1/coagent_pb";
import { C } from "./configuration";
import { Change, Kind, waitsFor } from "./differences";

/** A name boxes can use with ssh, as it will be after a restart, with what the server learnt about it at its start. */
export type SSHNameRow = { name: string; change?: Change; learnt?: SSHName };

export function canUseSSHName(entry: SSHName | undefined): boolean {
  return !!entry && !entry.problem;
}

/** The saved names and the removed ones that boxes can use until the restart, by name. */
export function sshNameRows(): SSHNameRow[] {
  const used = C.value?.sshNames ?? [];
  const names = new Set([...(C.value?.saved?.boxSshNames ?? []), ...used.map((entry) => entry.name)]);
  const row = (name: string): SSHNameRow => ({
    name,
    change: waitsFor(C.value?.pending ?? [], Kind.BOX_SSH_NAME, name),
    learnt: used.find((entry) => entry.name === name),
  });
  return [...names].map(row).sort((a, b) => a.name.localeCompare(b.name));
}

/** What tells on the server's machine whether a login with the name works; text that is no name yet stays NAME. */
export function checkCommand(text: string): string {
  const name = /^\w[\w.-]*$/.test(text) ? text : "NAME";
  return `env -u SSH_AUTH_SOCK ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ControlPath=none ${name} true`;
}

/** A Git host refuses the command `true` after a login that worked. */
export const CHECK_ANSWER =
  "“Permission denied” or “Host key verification failed” means that boxes cannot use the name. A Git host may answer with a message of its own.";

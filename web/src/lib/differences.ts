import {
  ConfigurationDifference_Change as Change,
  ConfigurationDifference_Kind as Kind,
  type ConfigurationDifference,
} from "../gen/coagent/v1/coagent_pb";

/** How an operator calls the setting that differs. */
export function named({ kind, name }: Pick<ConfigurationDifference, "kind" | "name">): string {
  switch (kind) {
    case Kind.DEFAULT_BOX_IMAGE:
      return "default image";
    case Kind.BOX_SECRET:
      return `secret ${name}`;
    case Kind.BOX_SSH_NAME:
      return `SSH name ${name}`;
    case Kind.PROVIDER:
      return `provider ${name}`;
    case Kind.MODEL:
      return `model ${name}`;
    case Kind.DEFAULT_MODEL:
      return "default model";
    default:
      return "other settings in config.yaml";
  }
}

const WORDS: Record<Change, string> = {
  [Change.UNSPECIFIED]: "",
  [Change.ADDED]: "added",
  [Change.CHANGED]: "changed",
  [Change.REMOVED]: "removed",
};

export const described = (difference: ConfigurationDifference) =>
  `${named(difference)}: ${WORDS[difference.change]}`;

export const count = (n: number, thing: string) => `${n} ${thing}${n === 1 ? "" : "s"}`;

/** Up to three names, then how many more there are. */
export function shortList(names: string[], shown = 3): string {
  const rest = names.length - shown;
  return rest > 0 ? `${names.slice(0, shown).join(", ")} and ${rest} more` : names.join(", ");
}

/** What a restart would do to one setting; undefined when it is the same in the file and in use. */
export const waitsFor = (pending: ConfigurationDifference[], kind: Kind, name = "") =>
  pending.find((difference) => difference.kind === kind && difference.name === name)?.change;

export { Change, Kind };

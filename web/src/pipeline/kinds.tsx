import {
  IconBrandNodejs,
  IconBrandPython,
  IconQuestionMark,
  IconSparkles,
  IconStack2,
  IconTerminal2,
  type Icon,
} from "@tabler/icons-react";
import { BlockKind } from "../gen/coagent/v1/coagent_pb";
import css from "./drawing.module.css";

type Kind = { kind: BlockKind; icon: Icon; about: string };

export const KINDS: Kind[] = [
  { kind: BlockKind.AI, icon: IconSparkles, about: "A model works in a session of its own" },
  { kind: BlockKind.BASH, icon: IconTerminal2, about: "Commands in the project's folder" },
  { kind: BlockKind.PYTHON, icon: IconBrandPython, about: "A script in Python" },
  { kind: BlockKind.JAVASCRIPT, icon: IconBrandNodejs, about: "A script in JavaScript" },
];

export const iconOf = (kind?: BlockKind): Icon =>
  kind === BlockKind.GROUP ? IconStack2 : (KINDS.find((k) => k.kind === kind)?.icon ?? IconQuestionMark);

export function KindIcon({ kind }: { kind: BlockKind }) {
  const Shape = iconOf(kind);
  return (
    <span className={css.kind} data-ai={kind === BlockKind.AI || undefined}>
      <Shape size={17} stroke={1.5} aria-hidden />
    </span>
  );
}

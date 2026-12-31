import {
  IconBrandNodejs,
  IconBrandPython,
  IconQuestionMark,
  IconSparkles,
  IconTerminal2,
  type Icon,
} from "@tabler/icons-react";
import { BlockKind } from "../gen/coagent/v1/coagent_pb";
import css from "./drawing.module.css";

type Kind = { kind: BlockKind; icon: Icon };

const KINDS: Kind[] = [
  { kind: BlockKind.AI, icon: IconSparkles },
  { kind: BlockKind.BASH, icon: IconTerminal2 },
  { kind: BlockKind.PYTHON, icon: IconBrandPython },
  { kind: BlockKind.JAVASCRIPT, icon: IconBrandNodejs },
];

export const iconOf = (kind?: BlockKind): Icon => KINDS.find((k) => k.kind === kind)?.icon ?? IconQuestionMark;

export function KindIcon({ kind }: { kind: BlockKind }) {
  const Shape = iconOf(kind);
  return (
    <span className={css.kind} data-ai={kind === BlockKind.AI || undefined}>
      <Shape size={17} stroke={1.5} aria-hidden />
    </span>
  );
}

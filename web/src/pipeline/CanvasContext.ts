import { createContext } from "react";
import type { BlockKind } from "../gen/coagent/v1/coagent_pb";

export type Adding = {
  after: (kind: BlockKind, block: string) => void;
  into: (kind: BlockKind, connection: string) => void;
};

export const CanvasContext = createContext<Adding | null>(null);

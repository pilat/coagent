import { createContext } from "react";
import type { Connection } from "../../gen/coagent/v1/coagent_pb";

export type RunMarks = {
  start: string;
  of: (block: string) => { shown: React.ReactNode; words: string; quiet: boolean; failed: boolean };
  wayOf: (connection: Connection) => "taken" | "passed" | undefined;
};

export const RunMarksContext = createContext<RunMarks | null>(null);

import type { OutputRow, SessionInput } from "../gen/coagent/v1/coagent_pb";

export type Log = {
  rows: OutputRow[];
  /** What the root received, oldest first; inbox ids, unrelated to row ids. */
  inputs: SessionInput[];
  loading: boolean;
  /** Rows or inputs exist before the first ones held. */
  earlier: boolean;
  loadingEarlier: boolean;
  /** First row ids of the pages loaded later than the one above them. */
  breaks: ReadonlySet<bigint>;
  /** Nothing older than this (ms) is drawn: one of the two lists is not loaded that far back yet. */
  floor: number;
  ended: boolean;
  error: string | null;
  missing?: boolean;
  next: bigint;
};

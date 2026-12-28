import { Typography } from "@mantine/core";
import { Md } from "../Md";
import css from "./run.module.css";

/** Text of a model, as Markdown under the rules of Md. */
export function Prose({ text }: { text: string }) {
  return (
    <Typography className={css.prose}>
      <Md text={text} />
    </Typography>
  );
}

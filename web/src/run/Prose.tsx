import { Typography } from "@mantine/core";
import { Md } from "../Md";
import css from "./prose.module.css";

export function Prose({ text }: { text: string }) {
  return (
    <Typography className={css.prose}>
      <Md text={text} />
    </Typography>
  );
}

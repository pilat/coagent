import { Group, Title } from "@mantine/core";
import { IconPlus, type Icon } from "@tabler/icons-react";
import type { ReactNode } from "react";
import css from "./ui.module.css";

type Props = {
  title?: string;
  icon?: Icon;
  /** Search and filters of a list, at the start of the header. */
  toolbar?: ReactNode;
  /** Buttons and figures, at its end. */
  actions?: ReactNode;
  /** A table or a list reaches the card's edges. */
  flush?: boolean;
  /** What can be done with the thing the card shows, along its lower edge. */
  foot?: ReactNode;
  className?: string;
  children?: ReactNode;
};

export function Card({ title, icon: CardIcon, toolbar, actions, flush, foot, className, children }: Props) {
  return (
    <section className={className ? `${css.card} ${className}` : css.card}>
      {title || toolbar || actions ? (
        <div className={css.cardHead}>
          <Group gap="md">
            {title ? (
              <div className={css.cardTitle}>
                {CardIcon ? <CardIcon size={15} stroke={1.5} aria-hidden /> : null}
                <Title order={2} c="var(--ui-text)">
                  {title}
                </Title>
              </div>
            ) : null}
            {toolbar}
          </Group>
          {actions ? <Group gap="sm">{actions}</Group> : null}
        </div>
      ) : null}
      {flush ? children : <div className={css.cardBody}>{children}</div>}
      {foot ? <div className={css.cardFoot}>{foot}</div> : null}
    </section>
  );
}

export function CardGrid({ children }: { children: ReactNode }) {
  return <div className={css.cards}>{children}</div>;
}

type AddProps = { label: string; hint?: string; disabled?: boolean; onClick: () => void };

/** The last place of a card grid: it opens the form of a new thing. */
export function AddCard({ label, hint, disabled, onClick }: AddProps) {
  return (
    <button type="button" className={css.add} disabled={disabled} onClick={onClick}>
      <IconPlus size={18} stroke={1.5} aria-hidden />
      {label}
      {hint ? <span className={css.addHint}>{hint}</span> : null}
    </button>
  );
}

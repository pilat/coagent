import { IconArrowRight, IconSparkles, IconTerminal2 } from "@tabler/icons-react";
import type { ReactNode } from "react";
import { blankPipeline, examplePipeline } from "../lib/pipelineNew";
import { hrefOf, type Route } from "../lib/route";
import { Miniature } from "./Miniature";
import css from "./first.module.css";

type OfferProps = { to: Route; picture: ReactNode; title: string; about: string; onChoose?: () => void };

function Offer({ to, picture, title, about, onChoose }: OfferProps) {
  return (
    <a className={css.offer} href={hrefOf(to)} onClick={onChoose}>
      <span className={css.ground}>{picture}</span>
      <span className={css.words}>
        <span className={css.title}>{title}</span>
        <span className={css.about}>{about}</span>
      </span>
    </a>
  );
}

function ChatPicture() {
  return (
    <span className={css.talk} aria-hidden>
      <span className={css.wish}>Lint after each change, and repair what it finds</span>
      <span className={css.made}>
        Built “Lint and repair”
        <span className={css.steps}>
          <IconSparkles size={13} /><IconArrowRight size={11} /><IconTerminal2 size={13} />
          <IconArrowRight size={11} /><IconSparkles size={13} />
        </span>
      </span>
    </span>
  );
}

export function PipelineOffers({ workDir, onChoose }: { workDir: string; onChoose?: () => void }) {
  return (
    <div className={css.offerFrame}>
      <div className={css.offers}>
        <Offer
          to={{ page: "pipeline", workDir, id: "example" }}
          picture={<Miniature pipeline={examplePipeline(workDir)} />}
          onChoose={onChoose}
          title="Implement, check, push"
          about="An AI does the task and a check judges it. What passes is pushed; what fails is repaired and checked."
        />
        <Offer
          to={{ page: "pipeline", workDir, id: "new" }}
          picture={<Miniature pipeline={blankPipeline(workDir)} />}
          onChoose={onChoose}
          title="Blank pipeline"
          about="Begin with an empty canvas and add AI blocks and scripts one after another."
        />
        <Offer
          to={{ page: "project", workDir, tab: "chat" }}
          picture={<ChatPicture />}
          onChoose={onChoose}
          title="Ask the project's chat"
          about="Say what should happen. The chat builds the pipeline, and changes it whenever you ask."
        />
      </div>
    </div>
  );
}

export function FirstPipeline({ workDir }: { workDir: string }) {
  return (
    <section className={css.first}>
      <h2 className={css.heading}>Say what a run of this project does</h2>
      <p className={css.lead}>
        A pipeline is made of blocks, each an AI or a script, and of connections that say what follows when a block
        succeeds or fails.
      </p>
      <PipelineOffers workDir={workDir} />
    </section>
  );
}

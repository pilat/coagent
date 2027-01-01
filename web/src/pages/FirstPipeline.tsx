import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { blankPipeline, examplePipeline } from "../lib/pipelineNew";
import { hrefOf } from "../lib/route";
import { Miniature } from "../pipeline/Miniature";
import css from "./first.module.css";

type OfferProps = { workDir: string; id: "new" | "example"; drawing: Pipeline; title: string; about: string };

function Offer({ workDir, id, drawing, title, about }: OfferProps) {
  return (
    <a className={css.offer} href={hrefOf({ page: "pipeline", workDir, id })}>
      <span className={css.ground}>
        <Miniature pipeline={drawing} />
      </span>
      <span className={css.words}>
        <span className={css.title}>{title}</span>
        <span className={css.about}>{about}</span>
      </span>
    </a>
  );
}

export function PipelineOffers({ workDir }: { workDir: string }) {
  return (
    <div className={css.offers}>
      <Offer
        workDir={workDir}
        id="example"
        drawing={examplePipeline(workDir)}
        title="Implement, check, push"
        about="An AI does the task and a check judges it. What passes is pushed; what fails is repaired and checked."
      />
      <Offer
        workDir={workDir}
        id="new"
        drawing={blankPipeline(workDir)}
        title="Blank pipeline"
        about="Begin with an empty canvas and add AI blocks and scripts one after another."
      />
    </div>
  );
}

export function FirstPipeline({ workDir }: { workDir: string }) {
  return (
    <section className={css.first}>
      <h2 className={css.heading}>Draw what a run of this project does</h2>
      <p className={css.lead}>
        A pipeline is made of blocks, each an AI or a script, and of connections that say what follows when a block
        succeeds or fails.
      </p>
      <PipelineOffers workDir={workDir} />
    </section>
  );
}

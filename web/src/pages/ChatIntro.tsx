import { IconArrowUpRight, IconMessageCircle } from "@tabler/icons-react";
import { readyQuestions } from "../lib/projectChat";
import css from "./chat.module.css";

/** Stands in place of the conversation until something was asked. */
export function ChatIntro({ workDir, onPick }: { workDir: string; onPick: (question: string) => void }) {
  return (
    <div className={css.intro} data-no-anchor>
      <div className={css.mark}>
        <IconMessageCircle size={20} stroke={1.5} aria-hidden />
      </div>
      <h2 className={css.heading}>Ask for a pipeline, or about a run</h2>
      <p className={css.lead}>
        This chat builds and changes the project's pipelines, starts and stops their runs, and looks into what a run
        did.
      </p>
      <ul className={css.questions}>
        {readyQuestions(workDir).map((question) => (
          <li key={question}>
            <button type="button" className={css.question} onClick={() => onPick(question)}>
              {question.endsWith(" ") ? `${question.trimEnd()} …` : question}
              <IconArrowUpRight size={15} stroke={1.5} aria-hidden />
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

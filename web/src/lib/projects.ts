import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { ProjectSchema, type Project } from "../gen/coagent/v1/coagent_pb";
import { runActivity, runsThatNeed } from "./runLists";
import { S, needs, stateOf } from "./store";

export function projectList(preset = ""): Project[] {
  const projects = new Map(S.projects.map((project) => [project.workDir, project]));
  // Discovery may omit a folder whose roots are still live.
  for (const root of S.roots.values()) {
    const workDir = root.projectDir;
    if (!workDir.trim() || projects.has(workDir)) continue;
    projects.set(workDir, create(ProjectSchema, {
      name: root.project || workDir.split("/").pop() || workDir,
      workDir,
      temporary: root.temp,
      lastActivity: root.at ? timestampFromDate(new Date(root.at)) : undefined,
    }));
  }
  if (preset.trim() && !projects.has(preset)) {
    projects.set(preset, create(ProjectSchema, {
      name: preset.split("/").pop() || preset,
      workDir: preset,
    }));
  }
  return [...projects.values()];
}

/** A project's name, also when its folder is no longer listed. */
export const projectName = (workDir: string) => projectList(workDir).find((p) => p.workDir === workDir)?.name ?? workDir;

export const projectOptions = () => projectList().map(({ workDir, name }) => ({
  value: workDir,
  label: `${name} · ${workDir}`,
}));

export type ProjectWork = { live: number; working: number; needs: number };

export function workOfProject(workDir: string): ProjectWork {
  const own = [...S.roots.values()].filter((root) => root.projectDir === workDir && !root.runId);
  const { running } = runActivity();
  const active = running.filter((run) => run.workDir === workDir).length;
  const working = own.filter((root) => stateOf(root).k === "working");
  return {
    live: own.filter((root) => !root.chat).length + working.filter((root) => root.chat).length + active,
    working: working.length + active,
    needs: own.filter(needs).length + runsThatNeed(workDir),
  };
}

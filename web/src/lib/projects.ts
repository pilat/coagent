import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { ProjectSchema, type Project } from "../gen/coagent/v1/coagent_pb";
import { S } from "./store";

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

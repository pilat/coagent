import { Button, Menu, ScrollArea } from "@mantine/core";
import { IconFolder, IconPlus } from "@tabler/icons-react";
import { projectList } from "../lib/projects";
import { hrefOf } from "../lib/route";

const LABEL = "New pipeline";
const ICON = <IconPlus size={14} stroke={2} />;

export function NewPipelineButton({ workDir }: { workDir?: string }) {
  if (workDir) {
    const href = hrefOf({ page: "pipeline", workDir, id: "new" });
    return (
      <Button component="a" variant="default" leftSection={ICON} href={href}>
        {LABEL}
      </Button>
    );
  }
  return (
    <Menu position="bottom-end" width={280}>
      <Menu.Target>
        <Button leftSection={ICON}>{LABEL}</Button>
      </Menu.Target>
      <Menu.Dropdown>
        <Menu.Label>In the project</Menu.Label>
        <ScrollArea.Autosize mah={320} type="auto">
          {projectList().map((project) => (
            <Menu.Item
              key={project.workDir}
              component="a"
              title={project.workDir}
              leftSection={<IconFolder size={15} stroke={1.5} aria-hidden />}
              href={hrefOf({ page: "pipeline", workDir: project.workDir, id: "new" })}
            >
              {project.name}
            </Menu.Item>
          ))}
        </ScrollArea.Autosize>
      </Menu.Dropdown>
    </Menu>
  );
}

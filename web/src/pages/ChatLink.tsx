import { Button } from "@mantine/core";
import { IconMessageCircle } from "@tabler/icons-react";
import { hrefOf } from "../lib/route";

export function ChatLink({ workDir }: { workDir?: string }) {
  return (
    <Button component="a" variant="default" leftSection={<IconMessageCircle size={15} stroke={1.5} />}
      href={hrefOf(workDir ? { page: "project", workDir, tab: "chat" } : { page: "projects" })}
    >
      {workDir ? "Ask the project's chat" : "Open a project's chat"}
    </Button>
  );
}

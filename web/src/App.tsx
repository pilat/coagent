import { useEffect } from "react";
import { Gate } from "./Gate";
import { startLive } from "./lib/live";
import { shownRoute } from "./lib/projectChat";
import { replaceRoute, useRoute, type Route } from "./lib/route";
import { recoverInterruptedUploads } from "./lib/send";
import { useConfigurationReads } from "./lib/configuration";
import { useStore } from "./lib/store";
import { useAuth } from "./lib/token";
import { EnvironmentsPage } from "./pages/EnvironmentsPage";
import { ModelsPage } from "./pages/ModelsPage";
import { PipelinePage } from "./pages/PipelinePage";
import { PipelinesPage } from "./pages/PipelinesPage";
import { ProvidersPage } from "./pages/ProvidersPage";
import { ProjectPage } from "./pages/ProjectPage";
import { ProjectsPage } from "./pages/ProjectsPage";
import { RunPage } from "./pages/RunPage";
import { RunsPage } from "./pages/RunsPage";
import { SessionPage } from "./pages/SessionPage";
import { SessionsPage } from "./pages/SessionsPage";
import { SecretsPage } from "./pages/SecretsPage";
import { SSHNamesPage } from "./pages/SSHNamesPage";
import { Shell } from "./Shell";

export function App() {
  const { token, notice } = useAuth();
  return token ? <Client /> : <Gate notice={notice} />;
}

function Page({ route }: { route: Route }) {
  switch (route.page) {
    case "projects":
      return <ProjectsPage />;
    case "project":
      return <ProjectPage key={route.workDir} workDir={route.workDir} tab={route.tab} pane={route.pane} chatSession={route.chatSession} />;
    case "pipelines":
      return <PipelinesPage />;
    case "pipeline":
      return <PipelinePage key={`${route.workDir}/${route.id}`} workDir={route.workDir} id={route.id} />;
    case "runs":
      return <RunsPage />;
    case "run":
      return <RunPage key={route.id} id={route.id} pane={route.pane} />;
    case "sessions":
      return <SessionsPage />;
    case "session":
      return <SessionPage key={route.id} id={route.id} pane={route.pane} />;
    case "environments":
      return <EnvironmentsPage />;
    case "secrets":
      return <SecretsPage />;
    case "ssh":
      return <SSHNamesPage />;
    case "providers":
      return <ProvidersPage />;
    case "models":
      return <ModelsPage key={route.provider} provider={route.provider} />;
  }
}

function Client() {
  useStore();
  useConfigurationReads();
  useEffect(() => {
    recoverInterruptedUploads();
    return startLive();
  }, []);
  const address = useRoute();
  const route = shownRoute(address);
  useEffect(() => {
    if (route !== address) replaceRoute(route);
  }, [address, route]);
  return (
    <Shell route={route}>
      <Page route={route} />
    </Shell>
  );
}

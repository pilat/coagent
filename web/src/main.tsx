import "./ui/tokens.css";
import "@fontsource-variable/geist";
import "@fontsource-variable/geist-mono";
import "@mantine/core/styles.layer.css";
import { Button, MantineProvider } from "@mantine/core";
import { IconAlertTriangle } from "@tabler/icons-react";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { Boundary } from "./Boundary";
import { styleNonce } from "./lib/nonce";
import { keepPlaces } from "./lib/place";
import { theme, themeVariables } from "./theme";
import { Empty } from "./ui/States";

// The hash brings a failing page back on reload, so the way out reloads on the runs.
function openRunsFresh() {
  history.replaceState(null, "", "#/runs");
  location.reload();
}

const crashed = (
  <Empty icon={IconAlertTriangle}>
    The page failed to render.
    <Button mt="md" onClick={openRunsFresh}>
      Open the runs
    </Button>
  </Empty>
);

keepPlaces();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <MantineProvider
      theme={theme}
      cssVariablesResolver={themeVariables}
      defaultColorScheme="auto"
      getStyleNonce={styleNonce}
    >
      <Boundary fallback={crashed}>
        <App />
      </Boundary>
    </MantineProvider>
  </StrictMode>,
);

import "@fontsource-variable/geist";
import "@fontsource-variable/geist-mono";
import "@mantine/core/styles.css";
import "./styles/demo.css";
import "./styles/app.css";
import "./styles/thread.css";
import "./styles/bridge.css";
import { Button, MantineProvider, Stack, Text } from "@mantine/core";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { Boundary } from "./Boundary";
import { styleNonce } from "./lib/nonce";
import { theme } from "./theme";

// The hash brings a failing page back on reload, so the way out reloads on the runs.
function openRunsFresh() {
  history.replaceState(null, "", "#/runs");
  location.reload();
}

const crashed = (
  <Stack p="xl" align="flex-start">
    <Text>The page failed to render.</Text>
    <Button onClick={openRunsFresh}>Open the runs</Button>
  </Stack>
);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <MantineProvider theme={theme} forceColorScheme="dark" getStyleNonce={styleNonce}>
      <Boundary fallback={crashed}>
        <App />
      </Boundary>
    </MantineProvider>
  </StrictMode>,
);

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { Boundary } from "./Boundary";
import "@fontsource-variable/geist";
import "@fontsource-variable/geist-mono";
import "./styles/demo.css";
import "./styles/proof.css";
import "./styles/app.css";
import "./styles/thread.css";
import "./styles/nav.css";

// The hash brings a failing view back on reload, so the way out reloads on Home.
function openHomeFresh() {
  history.replaceState(null, "", "#/home");
  location.reload();
}

const crashed = (
  <div className="proof-card">
    <p>The page failed to render.</p>
    <button className="btn pri" type="button" onClick={openHomeFresh}>
      Open Home
    </button>
  </div>
);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Boundary fallback={crashed}>
      <App />
    </Boundary>
  </StrictMode>,
);

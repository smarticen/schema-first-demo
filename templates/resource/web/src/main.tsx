import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ResourceApp } from "./app.js";

const root = document.getElementById("root");
if (!root) throw new Error("missing root");
createRoot(root).render(
  <StrictMode>
    <ResourceApp />
  </StrictMode>,
);

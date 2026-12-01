import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserBootstrap } from "./app/BrowserBootstrap";
import "./styles/index.css";

const root = document.getElementById("root");
if (!root) throw new Error("loomspan Console root element is missing");

createRoot(root).render(
  <StrictMode>
    <BrowserBootstrap />
  </StrictMode>,
);

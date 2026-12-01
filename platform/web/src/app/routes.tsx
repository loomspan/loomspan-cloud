import { createBrowserRouter, createMemoryRouter, Outlet, type RouteObject } from "react-router";
import { App, NotFound } from "./App";
import { cloudModules, consoleOnlyModules, type ConsoleModule } from "./modules";

function definitions(modules: readonly ConsoleModule[], profile: "console-only" | "cloud"): RouteObject[] {
  return [{
    path: "/",
    element: profile === "console-only" ? <App modules={modules} /> : <main id="main-content"><Outlet /></main>,
    children: [
      ...modules.flatMap((module) => module.routes),
      { path: "*", element: <NotFound /> },
    ],
  }];
}

export function browserRouter(profile: "console-only" | "cloud") {
  return createBrowserRouter(definitions(profile === "cloud" ? cloudModules : consoleOnlyModules, profile));
}

export function memoryRouter(path: string, modules: readonly ConsoleModule[] = consoleOnlyModules) {
  return createMemoryRouter(definitions(modules, "console-only"), { initialEntries: [path] });
}

export function cloudMemoryRouter(path: string) {
  return createMemoryRouter(definitions(cloudModules, "cloud"), { initialEntries: [path] });
}

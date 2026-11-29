import { createBrowserRouter, createMemoryRouter, type RouteObject } from "react-router";
import { App, NotFound } from "./App";
import { consoleOnlyModules, type ConsoleModule } from "./modules";

function definitions(modules: readonly ConsoleModule[]): RouteObject[] {
  return [{
    path: "/",
    element: <App modules={modules} />,
    children: [
      ...modules.flatMap((module) => module.routes),
      { path: "*", element: <NotFound /> },
    ],
  }];
}

export function browserRouter() {
  return createBrowserRouter(definitions(consoleOnlyModules));
}

export function memoryRouter(path: string, modules: readonly ConsoleModule[] = consoleOnlyModules) {
  return createMemoryRouter(definitions(modules), { initialEntries: [path] });
}

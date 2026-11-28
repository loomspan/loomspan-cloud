import { render, screen, within } from "@testing-library/react";
import { RouterProvider } from "react-router";
import { expect, test } from "vitest";
import { consoleOnlyModules } from "./modules";
import { memoryRouter } from "./routes";

test("renders the console shell and runtime compatibility version", () => {
  render(<RouterProvider router={memoryRouter("/")} />);
  expect(screen.getByRole("heading", { name: "loomspan Console" })).toBeVisible();
  expect(screen.getByRole("heading", { name: "Instance Overview" })).toBeVisible();
  expect(screen.getByRole("navigation", { name: "Console" })).toBeVisible();
  expect(screen.getByRole("complementary", { name: "Current target and live context" })).toBeVisible();
  expect(screen.getByRole("link", { name: "Skills" })).toHaveAttribute("href", "/skills");
  expect(screen.getByRole("link", { name: "Active Executions" })).toHaveAttribute("href", "/active-executions");
  expect(screen.getByRole("link", { name: "Traces" })).toHaveAttribute("href", "/traces");
  expect(screen.getByRole("link", { name: "Trace Storage" })).toHaveAttribute("href", "/trace-storage");
  expect(screen.getByRole("link", { name: "Settings" })).toHaveAttribute("href", "/settings/mcp");
  expect(screen.getByRole("link", { name: "Overview" })).toHaveAttribute("aria-current", "page");
  expect(screen.getByTestId("console-version")).toHaveTextContent("1.0.0-beta.10-SNAPSHOT");
});

test("does not retain the obsolete foundation deep route", () => {
  render(<RouterProvider router={memoryRouter("/foundation/deep-link")} />);
  expect(screen.getByRole("heading", { name: "This Console route does not exist" })).toBeVisible();
});

test("renders a safe not-found route as text", () => {
  const unsafe = `<img src=x onerror=alert("unsafe")>`;
  render(<RouterProvider router={memoryRouter(`/${encodeURIComponent(unsafe)}`)} />);
  expect(screen.getByRole("heading", { name: "This Console route does not exist" })).toBeVisible();
  expect(document.querySelector("main img, img[onerror]")).toBeNull();
});

test("registers links and routes from the same enabled modules", () => {
  const enabled = consoleOnlyModules.filter((module) => module.id === "standalone");
  render(<RouterProvider router={memoryRouter("/active-executions/example", enabled)} />);
  const navigation = screen.getByRole("navigation", { name: "Console" });
  expect(within(navigation).getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual(["/", "/target"]);
  expect(within(navigation).queryByText("Observability")).not.toBeInTheDocument();
  expect(within(navigation).queryByText("Configuration")).not.toBeInTheDocument();
  expect(screen.queryByRole("link", { name: /active executions/i })).not.toBeInTheDocument();
  expect(screen.getByRole("heading", { name: "This Console route does not exist" })).toBeVisible();
});

test("keeps Cloud management routes out of Console-only", () => {
  const router = memoryRouter("/applications");
  render(<RouterProvider router={router} />);
  const navigation = within(screen.getByRole("navigation", { name: "Console" }));
  expect(navigation.getAllByRole("link").map((link) => link.textContent)).toEqual([
    "Overview", "Target", "Skills", "Active Executions", "Traces", "Trace Storage", "Settings",
  ]);
  expect(navigation.queryByText(/management/i)).not.toBeInTheDocument();
  expect(screen.getByRole("heading", { name: "This Console route does not exist" })).toBeVisible();
});

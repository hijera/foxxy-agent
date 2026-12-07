import React from "react";
import { afterEach, expect, test, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { CommandsPanel } from "./CommandsPanel";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const untrustedRow = {
  name: "fakeenc_convert",
  binary: "fakeenc",
  permission: "allow",
  hash: "abc123",
  resolved_path: "C:/tools/fakeenc.exe",
  installed: true,
  trusted: false,
  source: "document",
};

test("an installed but untrusted profile offers the trust action and records it", async () => {
  const calls: string[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const url = String(input);
    calls.push(`${init?.method ?? "GET"} ${url}`);
    if (url.endsWith("/trust")) {
      expect(JSON.parse(String(init?.body))).toEqual({
        approved: true,
        expected_hash: untrustedRow.hash,
      });
      return json({ ...untrustedRow, trusted: true });
    }
    if (calls.filter((c) => c.startsWith("GET")).length > 1)
      return json({ items: [{ ...untrustedRow, trusted: true }] });
    return json({ items: [untrustedRow] });
  });

  render(<CommandsPanel appId="demo-app" />);
  expect(await screen.findByText("fakeenc_convert")).toBeInTheDocument();
  expect(screen.getByText("Not trusted")).toBeInTheDocument();

  fireEvent.click(screen.getByTestId("miniapps-command-trust-fakeenc_convert"));
  await waitFor(() =>
    expect(
      calls.some((c) =>
        c.includes(
          "/foxxycode/miniapps/demo-app/commands/fakeenc_convert/trust",
        ),
      ),
    ).toBe(true),
  );
  expect(await screen.findByText("Trusted")).toBeInTheDocument();
});

test("a missing binary offers the detected package managers with the exact command", async () => {
  vi.spyOn(globalThis, "fetch").mockResolvedValue(
    json({
      items: [
        {
          ...untrustedRow,
          resolved_path: undefined,
          installed: false,
          managers: [
            {
              id: "winget",
              package: "Fake.Enc",
              command: "winget install --id Fake.Enc -e",
            },
          ],
        },
      ],
    }),
  );
  render(<CommandsPanel appId="demo-app" />);
  const install = await screen.findByTestId(
    "miniapps-command-install-fakeenc_convert-winget",
  );
  expect(install).toHaveAttribute("title", "winget install --id Fake.Enc -e");
  expect(screen.getByText("Not installed")).toBeInTheDocument();
  // Nothing to trust yet: the approval binds to a resolved path.
  expect(
    screen.queryByTestId("miniapps-command-trust-fakeenc_convert"),
  ).toBeNull();
});

test("an install job endpoint that never answers gives up and clears the busy state", async () => {
  let polls = 0;
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const url = String(input);
    if (url.endsWith("/foxxycode/miniapps/demo-app/commands")) {
      return json({
        items: [
          {
            ...untrustedRow,
            resolved_path: undefined,
            installed: false,
            managers: [
              {
                id: "winget",
                package: "Fake.Enc",
                command: "winget install --id Fake.Enc -e",
              },
            ],
          },
        ],
      });
    }
    if (url.endsWith("/install")) {
      return json({
        id: "job-dead",
        kind: "command_install",
        status: "running",
      });
    }
    if (url.includes("/foxxycode/miniapp-command-installs/")) {
      polls += 1;
      return new Response(
        JSON.stringify({ error: { code: "not_found", message: "gone" } }),
        { status: 404, headers: { "Content-Type": "application/json" } },
      );
    }
    return json({});
  });

  render(<CommandsPanel appId="demo-app" />);
  const install = await screen.findByTestId(
    "miniapps-command-install-fakeenc_convert-winget",
  );
  fireEvent.click(install);
  await waitFor(() => expect(polls).toBeGreaterThanOrEqual(5), {
    timeout: 20000,
  });
  expect(await screen.findByRole("alert")).toBeInTheDocument();
  expect(
    screen.getByTestId("miniapps-command-install-fakeenc_convert-winget"),
  ).toBeEnabled();
});

test("an install job answering an unknown status stops the poll and clears the busy state", async () => {
  let polls = 0;
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const url = String(input);
    if (url.endsWith("/foxxycode/miniapps/demo-app/commands")) {
      return json({
        items: [
          {
            ...untrustedRow,
            resolved_path: undefined,
            installed: false,
            managers: [
              {
                id: "winget",
                package: "Fake.Enc",
                command: "winget install --id Fake.Enc -e",
              },
            ],
          },
        ],
      });
    }
    if (url.endsWith("/install")) {
      return json({
        id: "job-odd",
        kind: "command_install",
        status: "running",
      });
    }
    if (url.includes("/foxxycode/miniapp-command-installs/")) {
      polls += 1;
      // A status outside the known set must read as a failure, not reset the
      // failure counter and spin forever with every button disabled.
      return json({ id: "job-odd", kind: "command_install", status: "" });
    }
    return json({});
  });

  render(<CommandsPanel appId="demo-app" />);
  const install = await screen.findByTestId(
    "miniapps-command-install-fakeenc_convert-winget",
  );
  fireEvent.click(install);
  await waitFor(() => expect(polls).toBeGreaterThanOrEqual(1));
  expect(await screen.findByRole("alert")).toBeInTheDocument();
  expect(polls).toBeLessThan(3);
  expect(
    screen.getByTestId("miniapps-command-install-fakeenc_convert-winget"),
  ).toBeEnabled();
});

test("the panel renders nothing for an app without command profiles", async () => {
  vi.spyOn(globalThis, "fetch").mockResolvedValue(json({ items: [] }));
  const { container } = render(<CommandsPanel appId="demo-app" />);
  await waitFor(() => expect(container.firstChild).toBeNull());
});

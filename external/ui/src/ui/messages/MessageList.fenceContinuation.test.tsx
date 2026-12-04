import { fireEvent, render, screen } from "@testing-library/react";
import { expect, test } from "vitest";
import type { TranscriptItem } from "../chat/types";
import { MessageList } from "./MessageList";

function openThinking(container: HTMLElement) {
  const details = container.querySelector<HTMLDetailsElement>(
    "details.thinking-details",
  );
  if (!details) throw new Error("thinking details missing");
  details.open = true;
  fireEvent(details, new Event("toggle"));
}

test("a fence opened in reasoning continues in assistant content across a tool row and a render slice", () => {
  const items: TranscriptItem[] = [
    { id: "u1", type: "user_message", content: "inspect the code" },
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "Recent versions have:\n\n ```js\nconst before = 1",
    },
    {
      id: "t1",
      type: "tool_call",
      toolCallId: "call-1",
      title: "read",
      status: "completed",
    },
    {
      id: "a1",
      type: "assistant_message",
      content: "const after = 2\n```\n\nAfter the fence.",
    },
  ];

  const { container } = render(
    <MessageList items={items} renderStart={1} renderEnd={items.length} />,
  );
  openThinking(container);

  expect(
    container.querySelector(".thinking-body .md-code pre"),
  ).toHaveTextContent("const before = 1");
  expect(
    container.querySelector(".msg-assistant .md-code pre"),
  ).toHaveTextContent("const after = 2");
  expect(
    container.querySelector(".msg-assistant .md-code pre"),
  ).not.toHaveTextContent("After the fence.");
  expect(screen.getByText("After the fence.")).toBeInTheDocument();
});

test("a fence opened in an answer continues in late reasoning", () => {
  const items: TranscriptItem[] = [
    {
      id: "a1",
      type: "assistant_message",
      content: "Example:\n\n```ts\nconst first = 1",
    },
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "const second = 2\n```\n\nDone.",
    },
  ];

  const { container } = render(<MessageList items={items} />);
  openThinking(container);

  expect(
    container.querySelector(".thinking-body .md-code pre"),
  ).toHaveTextContent("const second = 2");
  expect(
    container.querySelector(".thinking-body .md-code pre"),
  ).not.toHaveTextContent("Done.");
  expect(screen.getByText("Done.")).toBeInTheDocument();
});

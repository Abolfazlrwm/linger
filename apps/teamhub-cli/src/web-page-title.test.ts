import { describe, expect, it } from "vitest";
import { htmlToMarkdown } from "./web-page.js";

const titleOf = async (title: string) =>
  (
    await htmlToMarkdown(
      `<html><head><title>${title}</title></head><body><main><p>Body.</p></main></body></html>`,
      "https://docs.example/sample",
    )
  ).title;

describe("page titles", () => {
  it("cuts a long title between characters", async () => {
    const title = await titleOf(`${"a".repeat(299)}😀${"b".repeat(20)}`);
    expect(title).toBe(`${"a".repeat(299)}😀`);
    expect(title).toBe(title?.toWellFormed());
  });

  it("keeps 300 characters of a title made of emoji", async () => {
    const title = await titleOf("🎉".repeat(400));
    expect(Array.from(title ?? "")).toHaveLength(300);
    expect(title).toBe(title?.toWellFormed());
  });

  it("leaves a short title as it is", async () => {
    expect(await titleOf("  Release   notes 😀 ")).toBe("Release notes 😀");
  });
});

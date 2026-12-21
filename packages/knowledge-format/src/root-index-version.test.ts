import { describe, expect, it } from "vitest";

import { normalizeOkfMarkdown, setOkfRootIndexVersion } from "./index.js";

describe("setOkfRootIndexVersion with an empty front matter", () => {
  it.each([
    ["---\n---\n# Index\n", '---\nokf_version: "0.2"\n---\n# Index\n'],
    ["---\r\n---\r\n# Index\r\n", '---\nokf_version: "0.2"\n---\n# Index\r\n'],
    ["---\n---", '---\nokf_version: "0.2"\n---\n'],
  ])("writes the version into the empty block of %j", (content, expected) => {
    expect(setOkfRootIndexVersion(content)).toBe(expected);
  });

  it("still adds a block to a page without one and replaces an old version", () => {
    expect(setOkfRootIndexVersion("# Index\n")).toBe(
      '---\nokf_version: "0.2"\n---\n\n# Index\n',
    );
    expect(
      setOkfRootIndexVersion(
        '---\ntitle: Home\nokf_version: "0.1"\n---\n# Index\n',
      ),
    ).toBe('---\ntitle: Home\nokf_version: "0.2"\n---\n# Index\n');
  });

  it.each([
    [
      "---\n---\n# Index\n\n---\n\n## Topics\n",
      '---\nokf_version: "0.2"\n---\n# Index\n\n---\n\n## Topics\n',
    ],
    [
      "---\n---\n---\n# Index\n",
      '---\nokf_version: "0.2"\n---\n---\n# Index\n',
    ],
  ])(
    "does not take a horizontal rule in the body for the closing delimiter: %j",
    (content, expected) => {
      expect(setOkfRootIndexVersion(content)).toBe(expected);
    },
  );

  it.each([
    "---\n---\nSummary: a: b\n---\nBody\n",
    "---\n---\n# Page\n\n---\n\nMore\n",
  ])("leaves the body after an empty front matter unchanged: %j", (content) => {
    expect(normalizeOkfMarkdown(content)).toBe(content);
  });

  it("leaves an empty front matter alone when normalizing", () => {
    expect(normalizeOkfMarkdown("---\n---\n# Page\n")).toBe(
      "---\n---\n# Page\n",
    );
  });
});

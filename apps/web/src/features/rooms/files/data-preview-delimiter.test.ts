import { describe, expect, it } from "vitest";

import { detectCsvDialect } from "./data-preview-delimiter";

describe("detectCsvDialect", () => {
  it.each([
    ["name,amount\nAda,1.5\n", ","],
    ["name;amount\nAda;1,5\n", ";"],
    ["name;amount\r\nAda;1,5\r\n", ";"],
    ["\n\nname;amount\nAda;1,5\n", ";"],
    ['"last, first";amount\n"Lovelace, Ada";1,5\n', ";"],
    ['"note; detail",amount\n"a; b",1\n', ","],
    ["name,note; detail\nAda,x\n", ","],
    ["single column\nwith; a semicolon later\n", ","],
    ["name;amount", ";"],
    ["", ","],
  ])("reads %j as separated by %j", (source, delimiter) => {
    expect(detectCsvDialect(source)).toEqual({ delimiter, skip: 0 });
  });

  it.each([
    ["sep=;\nname;amount\n", ";", 6],
    ["sep=,\r\nname,amount\r\n", ",", 7],
    ["sep=|\nname|amount\n", "|", 6],
    ["sep=\t\nname\tamount\n", "\t", 6],
    ["sep=;", ";", 5],
    ["SEP=;\r\nname;amount\r\n", ";", 7],
    ["sep=;\rname;amount\r", ";", 6],
    ["Sep=|\rname|amount\r", "|", 6],
  ])(
    "takes the delimiter %j names and skips that line",
    (source, delimiter, skip) => {
      expect(detectCsvDialect(source)).toEqual({ delimiter, skip });
    },
  );

  it("does not take a data row that starts with sep= for a directive", () => {
    expect(detectCsvDialect("sep=x,value\n1,2\n")).toEqual({
      delimiter: ",",
      skip: 0,
    });
  });
});

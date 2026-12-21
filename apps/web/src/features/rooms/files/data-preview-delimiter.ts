/** How far into a file the header row is searched for. */
const headerScanCharacters = 64 * 1024;

export interface CsvDialect {
  delimiter: string;
  /** Characters at the start of the file that are not data. */
  skip: number;
}

/**
 * Finds the delimiter of a .csv file. Spreadsheets in locales that write
 * decimals with a comma export "CSV" with semicolons, and Excel can name the
 * delimiter in a first line such as `sep=;`, which is not a data row.
 * Otherwise the header row decides: semicolons and no comma outside quotes
 * mean semicolon-separated; anything else stays comma-separated.
 */
export function detectCsvDialect(source: string): CsvDialect {
  const directive = /^sep=([,;|\t])(?:\r\n|\r|\n|$)/iu.exec(source);
  if (directive) {
    return { delimiter: directive[1]!, skip: directive[0].length };
  }

  let commas = 0;
  let semicolons = 0;
  let quoted = false;
  let started = false;
  const end = Math.min(source.length, headerScanCharacters);
  for (let index = 0; index < end; index += 1) {
    const character = source[index];
    if (character === '"') {
      quoted = !quoted;
      started = true;
    } else if (quoted) {
      continue;
    } else if (character === "\n" || character === "\r") {
      // Blank lines before the header are skipped, as the parser skips them.
      if (started) break;
    } else {
      started ||= character !== " " && character !== "\t";
      if (character === ",") commas += 1;
      if (character === ";") semicolons += 1;
    }
  }
  return { delimiter: semicolons > 0 && commas === 0 ? ";" : ",", skip: 0 };
}

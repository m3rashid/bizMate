"use client";

import { Fragment } from "react";

type DiffLine = { type: "same" | "added" | "removed"; line: string };

const MAX_LINES = 300;

// Line diff over pretty-printed JSON. The inputs are workflow definitions, so
// the line count is small enough for the O(n*m) table.
export function diffLines(before: string, after: string): DiffLine[] {
  const a = before.split("\n").slice(0, MAX_LINES);
  const b = after.split("\n").slice(0, MAX_LINES);
  const table: number[][] = Array.from({ length: a.length + 1 }, () =>
    Array.from({ length: b.length + 1 }, () => 0),
  );
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      table[i][j] =
        a[i] === b[j]
          ? table[i + 1][j + 1] + 1
          : Math.max(table[i + 1][j], table[i][j + 1]);
    }
  }

  const out: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      out.push({ type: "same", line: a[i] });
      i++;
      j++;
    } else if (table[i + 1][j] >= table[i][j + 1]) {
      out.push({ type: "removed", line: a[i] });
      i++;
    } else {
      out.push({ type: "added", line: b[j] });
      j++;
    }
  }
  while (i < a.length) out.push({ type: "removed", line: a[i++] });
  while (j < b.length) out.push({ type: "added", line: b[j++] });
  return out;
}

export function DefinitionDiff(props: { before: unknown; after: unknown }) {
  const lines = diffLines(
    JSON.stringify(props.before, null, 2),
    JSON.stringify(props.after, null, 2),
  );
  const changed = lines.some((line) => line.type !== "same");
  if (!changed) return <p className="text-xs text-disabled">No changes.</p>;

  return (
    <pre className="mt-1 max-h-52 overflow-auto rounded bg-secondary/10 p-2 text-xs">
      {lines.map((line, index) => (
        <Fragment key={index}>
          <span
            className={
              line.type === "added"
                ? "block bg-success/10 text-success"
                : line.type === "removed"
                  ? "block bg-danger/10 text-danger"
                  : "block text-disabled"
            }
          >
            {line.type === "added"
              ? "+ "
              : line.type === "removed"
                ? "- "
                : "  "}
            {line.line}
          </span>
        </Fragment>
      ))}
    </pre>
  );
}

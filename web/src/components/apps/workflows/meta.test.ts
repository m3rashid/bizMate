import { nextScheduleRun, payloadRows } from "./meta";
import { describe, expect, it } from "vitest";

describe("nextScheduleRun", () => {
  it("has no exact preview for interval schedules", () => {
    expect(nextScheduleRun({ mode: "interval" })).toBeNull();
  });

  it("finds the next daily occurrence in the chosen timezone", () => {
    // 09:30 in Asia/Kolkata: today's 09:00 has passed, so tomorrow 09:00 IST
    const now = new Date("2026-12-10T04:00:00Z");
    const next = nextScheduleRun(
      { mode: "daily", time: "09:00", timezone: "Asia/Kolkata" },
      now,
    );
    expect(next?.toISOString()).toBe("2026-12-11T03:30:00.000Z");
  });

  it("finds the next weekly occurrence on the chosen weekday", () => {
    // 2026-12-10 is a Thursday; the next Monday is 2026-12-14
    const now = new Date("2026-12-10T04:00:00Z");
    const next = nextScheduleRun(
      { mode: "weekly", weekday: 1, time: "09:00", timezone: "UTC" },
      now,
    );
    expect(next?.toISOString()).toBe("2026-12-14T09:00:00.000Z");
  });

  it("keeps today when the time has not passed yet", () => {
    const now = new Date("2026-12-10T04:00:00Z"); // 09:30 IST
    const next = nextScheduleRun(
      { mode: "daily", time: "18:00", timezone: "Asia/Kolkata" },
      now,
    );
    expect(next?.toISOString()).toBe("2026-12-10T12:30:00.000Z");
  });
});

describe("payloadRows", () => {
  it("flattens nested payloads into dotted rows", () => {
    expect(
      payloadRows({
        form_id: "f-1",
        response: { name: "Ada", score: 8, tags: ["a"] },
      }),
    ).toEqual([
      { key: "form_id", value: "f-1" },
      { key: "response.name", value: "Ada" },
      { key: "response.score", value: "8" },
      { key: "response.tags", value: '["a"]' },
    ]);
  });
});

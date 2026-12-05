import { describe, expect, it } from "vitest";
import {
  dailyIndex,
  dateLabel,
  dayNumber,
  fnv1a,
  istDate,
  loadPull,
  mulberry32,
  previousDate,
  pullIndex,
  pullStorageKey,
  savePull,
} from "../../src/scripts/card-logic";

const deckSize = 78;

function memoryStore(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial));
  return {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => {
      data.set(key, value);
    },
  };
}

function datesFrom(start: string, days: number): string[] {
  const first = new Date(`${start}T00:00:00Z`);
  return Array.from({ length: days }, (_, offset) => {
    const day = new Date(first);
    day.setUTCDate(first.getUTCDate() + offset);
    return day.toISOString().slice(0, 10);
  });
}

describe("istDate", () => {
  it("switches day at midnight in India, not UTC", () => {
    expect(istDate(new Date("2026-12-04T18:29:00Z"))).toBe("2026-12-04");
    expect(istDate(new Date("2026-12-04T18:31:00Z"))).toBe("2026-12-05");
    expect(istDate(new Date("2026-12-05T10:00:00Z"))).toBe("2026-12-05");
  });
});

describe("previousDate and dateLabel", () => {
  it("handles month and year boundaries", () => {
    expect(previousDate("2026-12-05")).toBe("2026-12-04");
    expect(previousDate("2027-01-01")).toBe("2026-12-31");
    expect(previousDate("2028-03-01")).toBe("2028-02-29");
  });

  it("formats a friendly label", () => {
    expect(dateLabel("2026-12-05")).toBe("Saturday, 5 December");
  });
});

describe("seeding helpers", () => {
  it("are stable", () => {
    expect(fnv1a("star-tarot:2026-12-05")).toBe(fnv1a("star-tarot:2026-12-05"));
    expect(fnv1a("a")).not.toBe(fnv1a("b"));
    const first = mulberry32(42);
    const second = mulberry32(42);
    expect([first(), first()]).toEqual([second(), second()]);
  });
});

describe("dailyIndex", () => {
  const twoYears = datesFrom("2025-06-01", 1100);

  it("gives everyone the same in-range card for a date", () => {
    for (const date of twoYears) {
      const index = dailyIndex(date, deckSize);
      expect(index).toBe(dailyIndex(date, deckSize));
      expect(index).toBeGreaterThanOrEqual(0);
      expect(index).toBeLessThan(deckSize);
    }
  });

  it("never shows the same card two days running", () => {
    for (const date of twoYears) {
      expect(dailyIndex(date, deckSize)).not.toBe(dailyIndex(previousDate(date), deckSize));
    }
  });

  it("shows every card exactly once in each 78-day cycle", () => {
    const cycle = datesFrom("2026-01-01", 78).map((date) => dailyIndex(date, deckSize));
    expect(new Set(cycle).size).toBe(78);
    const before = datesFrom("2025-10-15", 78).map((date) => dailyIndex(date, deckSize));
    expect(new Set(before).size).toBe(78);
  });

  it("counts days from the epoch, also before it", () => {
    expect(dayNumber("2026-01-01")).toBe(0);
    expect(dayNumber("2026-12-05")).toBe(338);
    expect(dayNumber("2025-12-31")).toBe(-1);
  });
});

describe("pullIndex", () => {
  it("never returns the excluded card and stays roughly uniform", () => {
    const counts = new Array<number>(deckSize).fill(0);
    for (let draw = 0; draw < 20000; draw++) {
      const index = pullIndex(deckSize, 17);
      expect(index).not.toBe(17);
      counts[index] = (counts[index] ?? 0) + 1;
    }
    const others = counts.filter((_, index) => index !== 17);
    expect(Math.min(...others)).toBeGreaterThan(150);
    expect(Math.max(...others)).toBeLessThan(380);
  });

  it("maps around the excluded card and rejects biased values", () => {
    const values = [0xffffffff, 0, 16, 17, 76];
    const fill = (buffer: Uint32Array<ArrayBuffer>) => {
      buffer[0] = values.shift() ?? 0;
      return buffer;
    };
    expect(pullIndex(deckSize, 17, fill)).toBe(0);
    expect(pullIndex(deckSize, 17, fill)).toBe(16);
    expect(pullIndex(deckSize, 17, fill)).toBe(18);
    expect(pullIndex(deckSize, 17, fill)).toBe(77);
    expect(pullIndex(deckSize, 0, () => new Uint32Array(new ArrayBuffer(4)))).toBe(1);
  });
});

describe("loadPull and savePull", () => {
  it("round-trips today's pull", () => {
    const store = memoryStore();
    expect(savePull(store, { date: "2026-12-05", cardId: "the-star" })).toBe(true);
    expect(loadPull(store, "2026-12-05")).toEqual({ date: "2026-12-05", cardId: "the-star" });
  });

  it("forgets yesterday's pull and ignores junk", () => {
    expect(
      loadPull(memoryStore({ [pullStorageKey]: '{"date":"2026-12-04","cardId":"the-sun"}' }), "2026-12-05"),
    ).toBeNull();
    expect(loadPull(memoryStore({ [pullStorageKey]: "{not json" }), "2026-12-05")).toBeNull();
    expect(loadPull(memoryStore({ [pullStorageKey]: '{"date":"2026-12-05","cardId":7}' }), "2026-12-05")).toBeNull();
    expect(loadPull(memoryStore({ [pullStorageKey]: "null" }), "2026-12-05")).toBeNull();
    expect(loadPull(memoryStore(), "2026-12-05")).toBeNull();
    expect(loadPull(null, "2026-12-05")).toBeNull();
  });

  it("survives storage that throws", () => {
    const broken = {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("quota");
      },
    };
    expect(loadPull(broken, "2026-12-05")).toBeNull();
    expect(savePull(broken, { date: "2026-12-05", cardId: "the-star" })).toBe(false);
    expect(savePull(null, { date: "2026-12-05", cardId: "the-star" })).toBe(false);
  });
});

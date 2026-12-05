export const timeZone = "Asia/Kolkata";
export const pullStorageKey = "star-tarot:pull";

export type SavedPull = { date: string; cardId: string };

type KeyValueStore = Pick<Storage, "getItem" | "setItem">;

const dateFormatter = new Intl.DateTimeFormat("en-CA", {
  timeZone,
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
});

const labelFormatter = new Intl.DateTimeFormat("en-IN", {
  timeZone: "UTC",
  weekday: "long",
  day: "numeric",
  month: "long",
});

export function istDate(now: Date): string {
  return dateFormatter.format(now);
}

export function previousDate(date: string): string {
  const day = new Date(`${date}T00:00:00Z`);
  day.setUTCDate(day.getUTCDate() - 1);
  return day.toISOString().slice(0, 10);
}

export function dateLabel(date: string): string {
  return labelFormatter.format(new Date(`${date}T00:00:00Z`));
}

export function fnv1a(text: string): number {
  let hash = 0x811c9dc5;
  for (const char of text) {
    hash ^= char.codePointAt(0) ?? 0;
    hash = Math.imul(hash, 0x01000193);
  }
  return hash >>> 0;
}

export function mulberry32(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const epoch = Date.UTC(2026, 0, 1);
const dayMs = 86_400_000;

export function dayNumber(date: string): number {
  return Math.round((Date.parse(`${date}T00:00:00Z`) - epoch) / dayMs);
}

function shuffledCycle(cycle: number, deckSize: number): number[] {
  const next = mulberry32(fnv1a(`star-tarot:cycle:${cycle}`));
  const order = Array.from({ length: deckSize }, (_, index) => index);
  for (let index = deckSize - 1; index > 0; index--) {
    const swap = Math.floor(next() * (index + 1));
    [order[index], order[swap]] = [order[swap] as number, order[index] as number];
  }
  return order;
}

function cycleOrder(cycle: number, deckSize: number): number[] {
  const order = shuffledCycle(cycle, deckSize);
  const previousLast = shuffledCycle(cycle - 1, deckSize).at(-1);
  if (deckSize > 1 && order[0] === previousLast) {
    [order[0], order[1]] = [order[1] as number, order[0] as number];
  }
  return order;
}

export function dailyIndex(date: string, deckSize: number): number {
  const day = dayNumber(date);
  const cycle = Math.floor(day / deckSize);
  const position = day - cycle * deckSize;
  return cycleOrder(cycle, deckSize)[position] ?? 0;
}

export function pullIndex(
  deckSize: number,
  exclude: number,
  fill: (buffer: Uint32Array<ArrayBuffer>) => Uint32Array<ArrayBuffer> = (buffer) => crypto.getRandomValues(buffer),
): number {
  const choices = deckSize - 1;
  const limit = Math.floor(0x100000000 / choices) * choices;
  const buffer = new Uint32Array(new ArrayBuffer(4));
  for (;;) {
    const value = fill(buffer)[0] ?? 0;
    if (value >= limit) continue;
    const pick = value % choices;
    return pick >= exclude ? pick + 1 : pick;
  }
}

function isSavedPull(value: unknown): value is SavedPull {
  if (typeof value !== "object" || value === null) return false;
  const record = value as Record<string, unknown>;
  return typeof record.date === "string" && typeof record.cardId === "string";
}

export function loadPull(storage: KeyValueStore | null, date: string): SavedPull | null {
  try {
    const raw = storage?.getItem(pullStorageKey);
    if (!raw) return null;
    const parsed: unknown = JSON.parse(raw);
    return isSavedPull(parsed) && parsed.date === date ? parsed : null;
  } catch {
    return null;
  }
}

export function savePull(storage: KeyValueStore | null, pull: SavedPull): boolean {
  try {
    storage?.setItem(pullStorageKey, JSON.stringify(pull));
    return storage !== null;
  } catch {
    return false;
  }
}

export function safeLocalStorage(): Storage | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

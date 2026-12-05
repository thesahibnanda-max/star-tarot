import { describe, expect, it } from "vitest";
import {
  characterCount,
  type FormContext,
  type FormValues,
  fieldMessage,
  formatWait,
  interpretResponse,
  outcomeMessage,
  resizeQuestions,
  toPayload,
  validate,
} from "../../src/scripts/form-logic";

const context: FormContext = {
  packages: [
    { id: "first_time", label: "First reading", questions: 1, price: 99 },
    { id: "triple", label: "3 questions", questions: 3, price: 349 },
  ],
  readingTypes: ["love", "career"],
  languages: ["english", "hindi"],
  limits: { question_min: 5, question_max: 500, details_max: 1500, name_max: 80, min_fill_ms: 3000 },
};

function values(overrides: Partial<FormValues> = {}): FormValues {
  return {
    packageId: "triple",
    readingType: "career",
    language: "hindi",
    questions: ["Will I get the job?", "Should I move cities?", "Is my manager fair?"],
    name: "",
    age: "",
    details: "",
    email: "riya@example.com",
    phone: "",
    website: "",
    ...overrides,
  };
}

describe("resizeQuestions", () => {
  it("keeps typed questions when growing and shrinking", () => {
    expect(resizeQuestions(["a"], 3)).toEqual(["a", "", ""]);
    expect(resizeQuestions(["a", "b", "c"], 1)).toEqual(["a"]);
    expect(resizeQuestions([], 0)).toEqual([]);
  });
});

describe("characterCount", () => {
  it("counts characters, not UTF-16 units", () => {
    expect(characterCount("क्या")).toBe(4);
    expect(characterCount("✨🔮")).toBe(2);
  });
});

describe("validate", () => {
  it("accepts a complete form", () => {
    expect(validate(values(), context)).toEqual({});
  });

  it("accepts every optional field when valid", () => {
    expect(
      validate(values({ name: "Riya", age: "27", phone: "+91 98765 43210", details: "Interview soon" }), context),
    ).toEqual({});
  });

  it.each<[string, Partial<FormValues>, Record<string, string>]>([
    ["missing package", { packageId: "" }, { package_id: "required" }],
    ["unknown package", { packageId: "ten" }, { package_id: "invalid" }],
    ["missing reading type", { readingType: "" }, { reading_type: "required" }],
    ["unknown reading type", { readingType: "lottery" }, { reading_type: "invalid" }],
    ["missing language", { language: "" }, { language: "required" }],
    ["unknown language", { language: "klingon" }, { language: "invalid" }],
    ["wrong question count", { questions: ["Will I get the job?"] }, { questions: "wrong_count" }],
    [
      "blank question",
      { questions: ["Will I get the job?", "   ", "Is my manager fair?"] },
      { "questions[1]": "required" },
    ],
    [
      "short question",
      { questions: ["Hi?", "Should I move cities?", "Is my manager fair?"] },
      { "questions[0]": "too_short" },
    ],
    [
      "long question",
      { questions: ["Will I get the job?", "Should I move cities?", "x".repeat(501)] },
      { "questions[2]": "too_long" },
    ],
    ["missing email", { email: " " }, { email: "required" }],
    ["bad email", { email: "riya@" }, { email: "invalid_email" }],
    ["email with spaces", { email: "ri ya@example.com" }, { email: "invalid_email" }],
    ["phone letters", { phone: "call me" }, { phone: "invalid_phone" }],
    ["age zero", { age: "0" }, { age: "out_of_range" }],
    ["age decimal", { age: "2.5" }, { age: "out_of_range" }],
    ["age too high", { age: "121" }, { age: "out_of_range" }],
    ["long name", { name: "n".repeat(81) }, { name: "too_long" }],
    ["long details", { details: "d".repeat(1501) }, { details: "too_long" }],
  ])("%s", (_, overrides, expected) => {
    expect(validate(values(overrides), context)).toEqual(expected);
  });
});

describe("toPayload", () => {
  it("trims fields, converts age and rounds elapsed time", () => {
    const payload = toPayload(
      values({ email: "  riya@example.com ", age: " 27 ", name: " Riya ", questions: ["  a?  "] }),
      4321.6,
    );
    expect(payload).toMatchObject({
      email: "riya@example.com",
      age: 27,
      name: "Riya",
      questions: ["a?"],
      elapsed_ms: 4322,
      website: "",
    });
  });

  it("sends a null age when empty and never a negative elapsed time", () => {
    const payload = toPayload(values(), -5);
    expect(payload.age).toBeNull();
    expect(payload.elapsed_ms).toBe(0);
  });
});

describe("fieldMessage", () => {
  it("explains question errors with the configured limits", () => {
    expect(fieldMessage("questions[2]", "too_short", context.limits)).toBe("Please write at least 5 characters.");
    expect(fieldMessage("questions[0]", "too_long", context.limits)).toContain("500");
    expect(fieldMessage("questions[1]", "required", context.limits)).toBe("Please write your question here.");
  });

  it("covers known field codes and falls back for unknown ones", () => {
    expect(fieldMessage("email", "invalid_email", context.limits)).toBe("Please check your email address.");
    expect(fieldMessage("details", "too_long", context.limits)).toContain("1500");
    expect(fieldMessage("mystery", "weird", context.limits)).toBe("Please check this field.");
    expect(fieldMessage("questions[0]", "weird", context.limits)).toBe("Please check this field.");
  });
});

describe("interpretResponse", () => {
  it("maps every backend status", () => {
    expect(interpretResponse(200, { status: "sent" }, null)).toEqual({ kind: "sent" });
    expect(
      interpretResponse(400, { error: "invalid_request", fields: { email: "invalid_email", bad: 3 } }, null),
    ).toEqual({ kind: "invalid", fields: { email: "invalid_email" } });
    expect(interpretResponse(400, { error: "malformed_json" }, null)).toEqual({ kind: "refresh" });
    expect(interpretResponse(403, "Forbidden", null)).toEqual({ kind: "refresh" });
    expect(interpretResponse(413, { error: "body_too_large" }, null)).toEqual({ kind: "too_large" });
    expect(interpretResponse(415, null, null)).toEqual({ kind: "refresh" });
    expect(interpretResponse(429, { error: "daily_limit", retry_after_seconds: 50000 }, "50000")).toEqual({
      kind: "daily_limit",
    });
    expect(interpretResponse(502, { error: "upstream_unavailable" }, null)).toEqual({ kind: "unavailable" });
    expect(interpretResponse(503, { error: "storage_unavailable" }, null)).toEqual({ kind: "unavailable" });
  });

  it("reads the retry time from the body, then the header, then defaults", () => {
    expect(interpretResponse(429, { error: "rate_limited", retry_after_seconds: 1800 }, "5")).toEqual({
      kind: "rate_limited",
      retryAfterSeconds: 1800,
    });
    expect(interpretResponse(429, { error: "rate_limited" }, "42")).toEqual({
      kind: "rate_limited",
      retryAfterSeconds: 42,
    });
    expect(interpretResponse(429, [], null)).toEqual({ kind: "rate_limited", retryAfterSeconds: 60 });
  });
});

describe("formatWait", () => {
  it("picks a friendly unit", () => {
    expect(formatWait(0)).toBe("1 second");
    expect(formatWait(45)).toBe("45 seconds");
    expect(formatWait(60)).toBe("1 minute");
    expect(formatWait(1800)).toBe("30 minutes");
    expect(formatWait(43200)).toBe("12 hours");
  });
});

describe("outcomeMessage", () => {
  it("adds the email fallback only when an email is configured", () => {
    expect(outcomeMessage({ kind: "unavailable" }, "hello@star.example")).toContain("hello@star.example");
    expect(outcomeMessage({ kind: "unavailable" }, "")).not.toContain("email us");
  });

  it("has a message for every outcome", () => {
    const outcomes = [
      { kind: "sent" },
      { kind: "invalid", fields: {} },
      { kind: "rate_limited", retryAfterSeconds: 120 },
      { kind: "daily_limit" },
      { kind: "refresh" },
      { kind: "too_large" },
      { kind: "unavailable" },
    ] as const;
    for (const outcome of outcomes) expect(outcomeMessage(outcome, "").length).toBeGreaterThan(10);
    expect(outcomeMessage({ kind: "rate_limited", retryAfterSeconds: 120 }, "")).toContain("2 minutes");
  });
});

export type Limits = {
  question_min: number;
  question_max: number;
  details_max: number;
  name_max: number;
  min_fill_ms: number;
};

export type PackageInfo = { id: string; label: string; questions: number; price: number };

export type FormContext = {
  packages: PackageInfo[];
  readingTypes: string[];
  languages: string[];
  limits: Limits;
};

export type FormValues = {
  packageId: string;
  readingType: string;
  language: string;
  questions: string[];
  name: string;
  age: string;
  details: string;
  email: string;
  phone: string;
  website: string;
};

export type Payload = {
  package_id: string;
  reading_type: string;
  language: string;
  questions: string[];
  name: string;
  age: number | null;
  details: string;
  email: string;
  phone: string;
  website: string;
  elapsed_ms: number;
};

export type FieldErrors = Record<string, string>;

export type Outcome =
  | { kind: "sent" }
  | { kind: "invalid"; fields: FieldErrors }
  | { kind: "rate_limited"; retryAfterSeconds: number }
  | { kind: "daily_limit" }
  | { kind: "refresh" }
  | { kind: "too_large" }
  | { kind: "unavailable" };

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const phonePattern = /^\+?[0-9(][0-9 ()-]{5,19}$/;
const integerPattern = /^\d+$/;

export function characterCount(value: string): number {
  return [...value].length;
}

export function findPackage(packages: PackageInfo[], id: string): PackageInfo | undefined {
  return packages.find((pkg) => pkg.id === id);
}

export function resizeQuestions(existing: string[], count: number): string[] {
  return Array.from({ length: count }, (_, index) => existing[index] ?? "");
}

export function validate(values: FormValues, context: FormContext): FieldErrors {
  const errors: FieldErrors = {};
  const { limits } = context;

  const pkg = findPackage(context.packages, values.packageId);
  if (!values.packageId) errors.package_id = "required";
  else if (!pkg) errors.package_id = "invalid";

  if (!values.readingType) errors.reading_type = "required";
  else if (!context.readingTypes.includes(values.readingType)) errors.reading_type = "invalid";

  if (!values.language) errors.language = "required";
  else if (!context.languages.includes(values.language)) errors.language = "invalid";

  const questions = values.questions.map((question) => question.trim());
  if (pkg && questions.length !== pkg.questions) errors.questions = "wrong_count";
  questions.forEach((question, index) => {
    const length = characterCount(question);
    const key = `questions[${index}]`;
    if (length === 0) errors[key] = "required";
    else if (length < limits.question_min) errors[key] = "too_short";
    else if (length > limits.question_max) errors[key] = "too_long";
  });

  const email = values.email.trim();
  if (!email) errors.email = "required";
  else if (characterCount(email) > 254 || !emailPattern.test(email)) errors.email = "invalid_email";

  const phone = values.phone.trim();
  if (phone && !phonePattern.test(phone)) errors.phone = "invalid_phone";

  const age = values.age.trim();
  if (age && (!integerPattern.test(age) || Number(age) < 1 || Number(age) > 120)) errors.age = "out_of_range";

  if (characterCount(values.name.trim()) > limits.name_max) errors.name = "too_long";
  if (characterCount(values.details.trim()) > limits.details_max) errors.details = "too_long";

  return errors;
}

export function toPayload(values: FormValues, elapsedMs: number): Payload {
  const age = values.age.trim();
  return {
    package_id: values.packageId,
    reading_type: values.readingType,
    language: values.language,
    questions: values.questions.map((question) => question.trim()),
    name: values.name.trim(),
    age: age === "" ? null : Number(age),
    details: values.details.trim(),
    email: values.email.trim(),
    phone: values.phone.trim(),
    website: values.website,
    elapsed_ms: Math.max(0, Math.round(elapsedMs)),
  };
}

export function fieldMessage(field: string, code: string, limits: Limits): string {
  if (field.startsWith("questions[")) {
    if (code === "required") return "Please write your question here.";
    if (code === "too_short") return `Please write at least ${limits.question_min} characters.`;
    if (code === "too_long") return `Please keep each question under ${limits.question_max} characters.`;
  }
  const key = `${field}:${code}`;
  const messages: Record<string, string> = {
    "package_id:required": "Please choose a package.",
    "package_id:invalid": "Please choose one of the packages above.",
    "reading_type:required": "Please choose what your reading is about.",
    "reading_type:invalid": "Please choose what your reading is about.",
    "language:required": "Please choose the language for your voice note.",
    "language:invalid": "Please choose the language for your voice note.",
    "questions:wrong_count": "Please fill in every question box.",
    "questions:required": "Please write your question.",
    "email:required": "We need your email to send you payment details.",
    "email:invalid_email": "Please check your email address.",
    "email:invalid": "Please check your email address.",
    "phone:invalid_phone": "Please enter a valid phone number, or leave it empty.",
    "phone:invalid": "Please enter a valid phone number, or leave it empty.",
    "age:out_of_range": "Age should be a number from 1 to 120, or leave it empty.",
    "name:too_long": `Please keep your name under ${limits.name_max} characters.`,
    "name:invalid": "Please write your name on one line.",
    "details:too_long": `Please keep this under ${limits.details_max} characters.`,
  };
  return messages[key] ?? "Please check this field.";
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function stringRecord(value: unknown): FieldErrors {
  if (!isRecord(value)) return {};
  return Object.fromEntries(
    Object.entries(value).filter((entry): entry is [string, string] => typeof entry[1] === "string"),
  );
}

export function interpretResponse(status: number, body: unknown, retryAfterHeader: string | null): Outcome {
  const data = isRecord(body) ? body : {};
  const code = typeof data.error === "string" ? data.error : "";

  if (status >= 200 && status < 300) return { kind: "sent" };
  if (status === 400 && code === "invalid_request") return { kind: "invalid", fields: stringRecord(data.fields) };
  if (status === 403) return { kind: "refresh" };
  if (status === 413) return { kind: "too_large" };
  if (status === 429) {
    if (code === "daily_limit") return { kind: "daily_limit" };
    const fromBody = typeof data.retry_after_seconds === "number" ? data.retry_after_seconds : Number.NaN;
    const fromHeader = Number(retryAfterHeader);
    const seconds = Number.isFinite(fromBody) && fromBody > 0 ? fromBody : fromHeader;
    return {
      kind: "rate_limited",
      retryAfterSeconds: Number.isFinite(seconds) && seconds > 0 ? Math.ceil(seconds) : 60,
    };
  }
  if (status === 400 || status === 415) return { kind: "refresh" };
  return { kind: "unavailable" };
}

export function formatWait(seconds: number): string {
  const plural = (value: number, unit: string) => `${value} ${unit}${value === 1 ? "" : "s"}`;
  if (seconds < 60) return plural(Math.max(1, Math.ceil(seconds)), "second");
  if (seconds < 3600) return plural(Math.ceil(seconds / 60), "minute");
  return plural(Math.ceil(seconds / 3600), "hour");
}

export function outcomeMessage(outcome: Outcome, contactEmail: string): string {
  const emailHint = contactEmail ? ` You can also email us at ${contactEmail}.` : "";
  switch (outcome.kind) {
    case "sent":
      return "Your request is in. We will reply to you by email.";
    case "invalid":
      return "Please fix the highlighted fields and try again.";
    case "rate_limited":
      return `You have sent a few requests already. Please try again in ${formatWait(outcome.retryAfterSeconds)}.${emailHint}`;
    case "daily_limit":
      return `We are fully booked for today. Please try again tomorrow.${emailHint}`;
    case "refresh":
      return "Something went wrong with this page. Please refresh it and try again.";
    case "too_large":
      return "Your message is a little too long. Please shorten your questions or details.";
    case "unavailable":
      return `We could not send your request right now. Please try again in a minute.${emailHint}`;
  }
}

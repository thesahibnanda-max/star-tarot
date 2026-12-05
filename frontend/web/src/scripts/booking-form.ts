import {
  characterCount,
  type FieldErrors,
  type FormContext,
  type FormValues,
  fieldMessage,
  findPackage,
  formatWait,
  interpretResponse,
  type Outcome,
  outcomeMessage,
  resizeQuestions,
  toPayload,
  validate,
} from "./form-logic";

type Config = FormContext & { contactEmail: string };
type Tone = "error" | "info";

const optionalFields = new Set(["name", "age", "details"]);

function textOf(form: HTMLFormElement, name: string): string {
  const field = form.elements.namedItem(name);
  return field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement || field instanceof HTMLSelectElement
    ? field.value
    : "";
}

async function readJSON(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch {
    return null;
  }
}

export function initBookingForm() {
  const form = document.querySelector<HTMLFormElement>("[data-booking-form]");
  const list = form?.querySelector<HTMLElement>("[data-question-list]");
  const template = form?.querySelector<HTMLTemplateElement>("[data-question-template]");
  const status = form?.querySelector<HTMLElement>("[data-status]");
  const submit = form?.querySelector<HTMLButtonElement>("[data-submit]");
  const submitLabel = form?.querySelector<HTMLElement>("[data-submit-label]");
  const card = form?.closest<HTMLElement>("[data-booking-card]");
  const success = card?.querySelector<HTMLElement>("[data-success]");
  const reset = card?.querySelector<HTMLButtonElement>("[data-reset]");
  const optional = form?.querySelector<HTMLDetailsElement>("[data-optional]");
  if (!form || !list || !template || !status || !submit || !submitLabel || !success || !reset || !optional) return;

  const config = JSON.parse(form.dataset.config ?? "{}") as Config;
  const { limits } = config;
  const idleLabel = submitLabel.textContent ?? "";
  const startedAt = performance.now();
  let busy = false;
  let countdown = 0;

  const questionInputs = () => [...list.querySelectorAll<HTMLTextAreaElement>("[data-question-input]")];
  const selectedPackageId = () => form.querySelector<HTMLInputElement>('input[name="package_id"]:checked')?.value ?? "";

  const updateCount = (input: HTMLTextAreaElement) => {
    const counter = input.closest("[data-question]")?.querySelector<HTMLElement>("[data-count]");
    if (counter) counter.textContent = `${characterCount(input.value)}/${limits.question_max}`;
  };

  const labelQuestions = () => {
    const blocks = [...list.querySelectorAll<HTMLElement>("[data-question]")];
    blocks.forEach((block, index) => {
      const label = block.querySelector<HTMLLabelElement>("[data-question-label]");
      if (label) label.textContent = blocks.length === 1 ? "Your question" : `Question ${index + 1}`;
    });
  };

  const buildQuestion = (index: number, value: string): HTMLElement => {
    const fragment = template.content.cloneNode(true) as DocumentFragment;
    const block = fragment.querySelector<HTMLElement>("[data-question]");
    const label = fragment.querySelector<HTMLLabelElement>("[data-question-label]");
    const input = fragment.querySelector<HTMLTextAreaElement>("[data-question-input]");
    const error = fragment.querySelector<HTMLElement>("[data-error-for]");
    const count = fragment.querySelector<HTMLElement>("[data-count]");
    if (!block || !label || !input || !error || !count) throw new Error("question template is incomplete");
    const id = `question-${index}`;
    label.htmlFor = id;
    input.id = id;
    input.value = value;
    error.id = `${id}-error`;
    error.dataset.errorFor = `questions[${index}]`;
    count.id = `${id}-count`;
    input.setAttribute("aria-describedby", `${error.id} ${count.id}`);
    updateCount(input);
    return block;
  };

  const renderQuestions = () => {
    const pkg = findPackage(config.packages, selectedPackageId());
    const inputs = questionInputs();
    if (!pkg || inputs.length === pkg.questions) {
      labelQuestions();
      return;
    }
    const values = resizeQuestions(
      inputs.map((input) => input.value),
      pkg.questions,
    );
    list.replaceChildren(...values.map((value, index) => buildQuestion(index, value)));
    labelQuestions();
    clearError("questions");
  };

  const controlFor = (field: string): HTMLElement | null => {
    const question = /^questions\[(\d+)]$/.exec(field);
    if (question) return questionInputs()[Number(question[1])] ?? null;
    if (field === "questions") return questionInputs()[0] ?? null;
    if (field === "package_id") return form.querySelector<HTMLInputElement>('input[name="package_id"]');
    const element = form.elements.namedItem(field);
    return element instanceof HTMLElement ? element : null;
  };

  function clearError(field: string) {
    const message = form?.querySelector<HTMLElement>(`[data-error-for="${CSS.escape(field)}"]`);
    if (message) {
      message.textContent = "";
      message.hidden = true;
    }
    controlFor(field)?.removeAttribute("aria-invalid");
  }

  const clearErrors = () => {
    for (const message of form.querySelectorAll<HTMLElement>("[data-error-for]")) {
      message.textContent = "";
      message.hidden = true;
    }
    for (const control of form.querySelectorAll("[aria-invalid]")) control.removeAttribute("aria-invalid");
  };

  const showErrors = (errors: FieldErrors) => {
    clearErrors();
    let first: HTMLElement | null = null;
    for (const [field, code] of Object.entries(errors)) {
      const message = form.querySelector<HTMLElement>(`[data-error-for="${CSS.escape(field)}"]`);
      if (message) {
        message.textContent = fieldMessage(field, code, limits);
        message.hidden = false;
      }
      const control = controlFor(field);
      control?.setAttribute("aria-invalid", "true");
      if (optionalFields.has(field)) optional.open = true;
      if (!first && control) first = control;
    }
    first?.focus();
  };

  const setStatus = (text: string, tone: Tone) => {
    status.textContent = text;
    status.dataset.tone = tone;
  };

  const setBusy = (value: boolean) => {
    busy = value;
    submit.disabled = value || countdown > 0;
    submitLabel.textContent = value ? "Sending your request…" : idleLabel;
  };

  const startCountdown = (seconds: number) => {
    if (seconds > 300) {
      setStatus(outcomeMessage({ kind: "rate_limited", retryAfterSeconds: seconds }, config.contactEmail), "error");
      return;
    }
    countdown = seconds;
    submit.disabled = true;
    const tick = () => {
      if (countdown <= 0) {
        submit.disabled = busy;
        setStatus("You can send your request now.", "info");
        return;
      }
      setStatus(`Please wait ${formatWait(countdown)} before trying again.`, "error");
      countdown -= 1;
      window.setTimeout(tick, 1000);
    };
    tick();
  };

  const readValues = (): FormValues => ({
    packageId: selectedPackageId(),
    readingType: textOf(form, "reading_type"),
    language: textOf(form, "language"),
    questions: questionInputs().map((input) => input.value),
    name: textOf(form, "name"),
    age: textOf(form, "age"),
    details: textOf(form, "details"),
    email: textOf(form, "email"),
    phone: textOf(form, "phone"),
    website: textOf(form, "website"),
  });

  const showSuccess = (values: FormValues) => {
    const pkg = findPackage(config.packages, values.packageId);
    form.hidden = true;
    success.hidden = false;
    success.focus();
    success.scrollIntoView({ block: "center", behavior: "smooth" });
    if (pkg) {
      window.dispatchEvent(
        new CustomEvent("startarot:lead", { detail: { packageLabel: pkg.label, value: pkg.price } }),
      );
    }
  };

  const handleOutcome = (outcome: Outcome, values: FormValues) => {
    if (outcome.kind === "sent") {
      setStatus("", "info");
      showSuccess(values);
      return;
    }
    if (outcome.kind === "invalid") showErrors(outcome.fields);
    if (outcome.kind === "rate_limited") {
      startCountdown(outcome.retryAfterSeconds);
      return;
    }
    setStatus(outcomeMessage(outcome, config.contactEmail), "error");
  };

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (busy || countdown > 0) return;

    const values = readValues();
    const errors = validate(values, config);
    if (Object.keys(errors).length > 0) {
      showErrors(errors);
      setStatus(outcomeMessage({ kind: "invalid", fields: errors }, config.contactEmail), "error");
      return;
    }

    clearErrors();
    setStatus("", "info");
    setBusy(true);
    let outcome: Outcome;
    try {
      const response = await fetch("/api/contact", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify(toPayload(values, performance.now() - startedAt)),
        credentials: "same-origin",
      });
      outcome = interpretResponse(response.status, await readJSON(response), response.headers.get("Retry-After"));
    } catch {
      outcome = { kind: "unavailable" };
    }
    setBusy(false);
    handleOutcome(outcome, values);
  });

  form.addEventListener("change", (event) => {
    const target = event.target;
    if (target instanceof HTMLInputElement && target.name === "package_id") {
      clearError("package_id");
      renderQuestions();
    }
    if (target instanceof HTMLSelectElement) clearError(target.name);
  });

  form.addEventListener("input", (event) => {
    const target = event.target;
    if (target instanceof HTMLTextAreaElement && target.matches("[data-question-input]")) {
      updateCount(target);
      clearError(
        target.closest("[data-question]")?.querySelector("[data-error-for]")?.getAttribute("data-error-for") ?? "",
      );
      return;
    }
    if (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement) clearError(target.name);
  });

  reset.addEventListener("click", () => {
    form.reset();
    renderQuestions();
    for (const input of questionInputs()) updateCount(input);
    clearErrors();
    setStatus("", "info");
    success.hidden = true;
    form.hidden = false;
    form.querySelector<HTMLInputElement>('input[name="package_id"]:checked')?.focus();
  });

  for (const trigger of document.querySelectorAll<HTMLElement>("[data-choose-package]")) {
    trigger.addEventListener("click", () => {
      const radio = form.querySelector<HTMLInputElement>(
        `input[name="package_id"][value="${CSS.escape(trigger.dataset.choosePackage ?? "")}"]`,
      );
      if (!radio) return;
      radio.checked = true;
      clearError("package_id");
      renderQuestions();
    });
  }

  for (const input of questionInputs()) updateCount(input);
  labelQuestions();
}

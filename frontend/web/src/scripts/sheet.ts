export function initBookingSheet() {
  const sheet = document.querySelector<HTMLDialogElement>("[data-sheet]");
  const slot = sheet?.querySelector<HTMLElement>("[data-sheet-slot]");
  const bar = document.querySelector<HTMLElement>("[data-sticky-bar]");
  const openButton = bar?.querySelector<HTMLButtonElement>("[data-open-sheet]");
  const closeButton = sheet?.querySelector<HTMLButtonElement>("[data-close-sheet]");
  const home = document.querySelector<HTMLElement>("[data-booking-home]");
  const card = home?.querySelector<HTMLElement>("[data-booking-card]");
  const hero = document.querySelector<HTMLElement>("[data-hero]");
  const bookSection = document.querySelector<HTMLElement>("[data-book-section]");
  if (!sheet || !slot || !bar || !openButton || !closeButton || !home || !card || !hero || !bookSection) return;

  let heroVisible = true;
  let bookVisible = false;
  const competingVisible = new Set<Element>();

  const renderBar = () => {
    const visible = !heroVisible && !bookVisible && competingVisible.size === 0 && !sheet.open;
    bar.dataset.visible = String(visible);
    openButton.tabIndex = visible ? 0 : -1;
  };

  let returnFocus: HTMLElement = openButton;

  const open = (trigger: HTMLElement, focusQuestion: boolean) => {
    returnFocus = trigger;
    slot.append(card);
    document.documentElement.classList.add("overflow-hidden");
    sheet.showModal();
    renderBar();
    card.querySelector<HTMLInputElement>('input[name="package_id"]:checked')?.focus({ preventScroll: true });
    if (focusQuestion) {
      requestAnimationFrame(async () => {
        const question = card.querySelector<HTMLTextAreaElement>("[data-question-input]");
        if (!question) return;
        question.focus({ preventScroll: true });
        await Promise.allSettled(sheet.getAnimations().map((animation) => animation.finished));
        question.scrollIntoView({ block: "center", behavior: "smooth" });
      });
    }
  };

  const restore = () => {
    home.prepend(card);
    document.documentElement.classList.remove("overflow-hidden");
    renderBar();
    returnFocus.focus({ preventScroll: true });
  };

  openButton.addEventListener("click", () => open(openButton, false));
  for (const trigger of document.querySelectorAll<HTMLElement>("[data-open-booking]")) {
    trigger.addEventListener("click", () => open(trigger, true));
  }
  closeButton.addEventListener("click", () => sheet.close());
  sheet.addEventListener("close", restore);
  sheet.addEventListener("click", (event) => {
    if (event.target === sheet) sheet.close();
  });

  new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (entry.target === hero) heroVisible = entry.isIntersecting;
        if (entry.target === bookSection) bookVisible = entry.isIntersecting;
      }
      renderBar();
    },
    { rootMargin: "0px 0px -15% 0px" },
  ).observe(hero);

  new IntersectionObserver(
    (entries) => {
      for (const entry of entries) bookVisible = entry.isIntersecting;
      renderBar();
    },
    { threshold: 0.05 },
  ).observe(bookSection);

  const competing = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (entry.isIntersecting) competingVisible.add(entry.target);
      else competingVisible.delete(entry.target);
    }
    renderBar();
  });
  for (const element of document.querySelectorAll("[data-hides-sticky-bar]")) competing.observe(element);
}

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

  const renderBar = () => {
    const visible = !heroVisible && !bookVisible && !sheet.open;
    bar.dataset.visible = String(visible);
    openButton.tabIndex = visible ? 0 : -1;
  };

  const open = () => {
    slot.append(card);
    document.documentElement.classList.add("overflow-hidden");
    sheet.showModal();
    renderBar();
    card.querySelector<HTMLInputElement>('input[name="package_id"]:checked')?.focus({ preventScroll: true });
  };

  const restore = () => {
    home.prepend(card);
    document.documentElement.classList.remove("overflow-hidden");
    renderBar();
    openButton.focus({ preventScroll: true });
  };

  openButton.addEventListener("click", open);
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
}

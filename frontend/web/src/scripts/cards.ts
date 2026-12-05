import { type ServedCard, servedDeckSchema } from "../lib/deck";
import { dailyIndex, dateLabel, istDate, loadPull, pullIndex, safeLocalStorage, savePull } from "./card-logic";
import {
  chosenPose,
  departedPose,
  fanPose,
  fanStep,
  type Pose,
  pilePose,
  poseTransform,
  riffledPose,
} from "./card-motion";

const easeOut = "cubic-bezier(0.16, 1, 0.3, 1)";
const easeInOut = "cubic-bezier(0.45, 0, 0.2, 1)";
const flipKeyframes: Keyframe[] = [
  { transform: "rotateY(0deg) scale(1)" },
  { transform: "rotateY(90deg) scale(1.06)", offset: 0.5 },
  { transform: "rotateY(180deg) scale(1)" },
];

function prefersReducedMotion(): boolean {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

function settle(animation: Animation): Promise<void> {
  return animation.finished.then(
    () => undefined,
    () => undefined,
  );
}

function renderKeywords(list: HTMLElement, keywords: string[]) {
  list.replaceChildren(
    ...keywords.map((keyword) => {
      const item = document.createElement("li");
      item.textContent = keyword;
      return item;
    }),
  );
}

function loadFace(container: Element, card: ServedCard, sizes: string): Promise<void> {
  const face = container.querySelector<HTMLElement>("[data-card-face]");
  if (!face) return Promise.resolve();

  const picture = document.createElement("picture");
  for (const [type, srcset] of [
    ["image/avif", card.image.avif],
    ["image/webp", card.image.webp],
  ] as const) {
    const source = document.createElement("source");
    source.type = type;
    source.srcset = srcset;
    source.sizes = sizes;
    picture.append(source);
  }
  const image = document.createElement("img");
  image.src = card.image.jpg;
  image.alt = card.name;
  image.width = card.image.width;
  image.height = card.image.height;
  image.decoding = "async";
  picture.append(image);
  face.replaceChildren(picture);

  return image.decode().catch(
    () =>
      new Promise<void>((resolve) => {
        if (image.complete) resolve();
        image.addEventListener("load", () => resolve(), { once: true });
        image.addEventListener("error", () => resolve(), { once: true });
      }),
  );
}

function whenNear(element: Element, rootMargin: string, threshold = 0): Promise<void> {
  return new Promise((resolve) => {
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          observer.disconnect();
          resolve();
        }
      },
      { rootMargin, threshold },
    );
    observer.observe(element);
  });
}

class Motion {
  readonly reduced = prefersReducedMotion();
  private readonly poses = new WeakMap<HTMLElement, string>();

  place(element: HTMLElement, pose: Pose, zIndex?: number) {
    const transform = poseTransform(pose);
    this.poses.set(element, transform);
    element.style.transform = transform;
    if (zIndex !== undefined) element.style.zIndex = String(zIndex);
  }

  move(element: HTMLElement, pose: Pose, options: KeyframeAnimationOptions): Promise<void> {
    const from = this.poses.get(element) ?? element.style.transform;
    this.place(element, pose);
    if (this.reduced) return Promise.resolve();
    return settle(
      element.animate([{ transform: from }, { transform: poseTransform(pose) }], { fill: "backwards", ...options }),
    );
  }

  path(element: HTMLElement, frames: Keyframe[], options: KeyframeAnimationOptions): Promise<void> {
    if (this.reduced) return Promise.resolve();
    return settle(element.animate(frames, { fill: "backwards", ...options }));
  }

  flip(card: HTMLElement, duration = 760): Promise<void> {
    card.classList.add("is-flipped");
    const inner = card.querySelector<HTMLElement>("[data-flip-inner]");
    if (!inner || this.reduced) return Promise.resolve();
    return settle(inner.animate(flipKeyframes, { duration, easing: "cubic-bezier(0.45, 0.05, 0.25, 1)" }));
  }

  fadeIn(elements: Iterable<HTMLElement>, stagger = 70): Promise<void> {
    const runs = [...elements].map((element, index) => {
      element.style.opacity = "1";
      return this.path(
        element,
        [
          { opacity: 0, transform: "translateY(14px)" },
          { opacity: 1, transform: "translateY(0)" },
        ],
        { duration: 520, delay: index * stagger, easing: easeOut },
      );
    });
    return Promise.all(runs).then(() => undefined);
  }

  async swapText(element: HTMLElement, text: string) {
    if (element.textContent === text) return;
    await this.path(element, [{ opacity: 1 }, { opacity: 0 }], { duration: 140, easing: "ease-in", fill: "forwards" });
    element.textContent = text;
    await this.path(element, [{ opacity: 0 }, { opacity: 1 }], { duration: 260, easing: "ease-out" });
    for (const animation of element.getAnimations()) animation.cancel();
  }
}

export function initCards() {
  const section = document.querySelector<HTMLElement>("[data-cards]");
  if (!section) return;

  const dailyCard = section.querySelector<HTMLElement>("[data-daily-card]");
  const dailyDate = section.querySelector<HTMLElement>("[data-daily-date]");
  const dailySkeleton = section.querySelector<HTMLElement>("[data-daily-skeleton]");
  const dailyText = section.querySelector<HTMLElement>("[data-daily-text]");
  const dailyName = section.querySelector<HTMLElement>("[data-daily-name]");
  const dailyKeywords = section.querySelector<HTMLElement>("[data-daily-keywords]");
  const dailyMessage = section.querySelector<HTMLElement>("[data-daily-message]");
  const hint = section.querySelector<HTMLElement>("[data-pull-hint]");
  const shuffle = section.querySelector<HTMLButtonElement>("[data-shuffle]");
  const shuffleRow = section.querySelector<HTMLElement>("[data-shuffle-row]");
  const stage = section.querySelector<HTMLElement>("[data-pull-cards]");
  const pullCards = [...section.querySelectorAll<HTMLButtonElement>("[data-pull-card]")];
  const result = section.querySelector<HTMLElement>("[data-pull-result]");
  const pullName = section.querySelector<HTMLElement>("[data-pull-name]");
  const pullKeywords = section.querySelector<HTMLElement>("[data-pull-keywords]");
  const pullMessage = section.querySelector<HTMLElement>("[data-pull-message]");
  const share = section.querySelector<HTMLButtonElement>("[data-share]");
  const status = section.querySelector<HTMLElement>("[data-cards-status]");
  if (
    !dailyCard ||
    !dailyDate ||
    !dailySkeleton ||
    !dailyText ||
    !dailyName ||
    !dailyKeywords ||
    !dailyMessage ||
    !hint ||
    !shuffle ||
    !shuffleRow ||
    !stage ||
    pullCards.length === 0 ||
    !result ||
    !pullName ||
    !pullKeywords ||
    !pullMessage ||
    !share ||
    !status
  ) {
    return;
  }

  const motion = new Motion();
  const today = istDate(new Date());
  const storage = safeLocalStorage();
  const pullSizes = "(min-width: 640px) 176px, 152px";
  dailyDate.textContent = dateLabel(today);
  pullCards.forEach((card, index) => {
    motion.place(card, pilePose(index), index + 1);
  });

  let deckPromise: Promise<ServedCard[]> | null = null;
  const loadDeck = () => {
    deckPromise ??= fetch("/deck.json", { headers: { Accept: "application/json" } })
      .then((response) => {
        if (!response.ok) throw new Error(`deck.json: ${response.status}`);
        return response.json();
      })
      .then((raw: unknown) => servedDeckSchema.parse(raw));
    return deckPromise;
  };

  const failed = () => {
    deckPromise = null;
    dailyName.textContent = "The cards are resting";
    dailyMessage.textContent = "We could not load the deck just now. Please refresh the page to try again.";
    dailySkeleton.hidden = true;
    dailyText.style.opacity = "1";
  };

  let pulledCard: ServedCard | null = null;

  const fillResult = (card: ServedCard) => {
    pulledCard = card;
    pullName.textContent = card.name;
    renderKeywords(pullKeywords, card.keywords);
    pullMessage.textContent = card.message;
    share.hidden = typeof navigator.share !== "function";
    status.textContent = `You pulled ${card.name}. ${card.message}`;
  };

  const revealResult = async () => {
    const parts = [...result.querySelectorAll<HTMLElement>("[data-reveal]")];
    for (const part of parts) part.style.opacity = "0";
    result.hidden = false;
    await motion.fadeIn(parts, 90);
  };

  const bringStageIntoView = () => {
    const top = stage.getBoundingClientRect().top;
    const bottomRoom = window.innerHeight - stage.getBoundingClientRect().bottom;
    if (top < 56 || bottomRoom < 140) {
      window.scrollBy({ top: top - 72, behavior: motion.reduced ? "auto" : "smooth" });
    }
  };

  const settleOthers = (chosen: HTMLButtonElement, step: number) =>
    pullCards
      .filter((card) => card !== chosen)
      .map((card, order) => {
        card.disabled = true;
        card.style.pointerEvents = "none";
        const index = pullCards.indexOf(card);
        return Promise.all([
          motion.move(card, departedPose(index, step, pullCards.length), {
            duration: 420,
            delay: order * 35,
            easing: easeInOut,
          }),
          motion.path(card, [{ opacity: 1 }, { opacity: 0 }], {
            duration: 360,
            delay: order * 35,
            easing: "ease-in",
            fill: "forwards",
          }),
        ]).then(() => {
          card.style.visibility = "hidden";
        });
      });

  const restorePull = async (deck: ServedCard[]) => {
    const saved = loadPull(storage, today);
    const card = saved && deck.find((candidate) => candidate.id === saved.cardId);
    if (!card) return;
    const chosen = pullCards[Math.floor(pullCards.length / 2)] as HTMLButtonElement;
    shuffleRow.hidden = true;
    shuffle.hidden = true;
    hint.textContent = `Your card today is still ${card.name}. A new pull unlocks tomorrow.`;
    for (const other of pullCards) {
      other.disabled = true;
      if (other !== chosen) other.style.visibility = "hidden";
    }
    motion.place(chosen, chosenPose, 50);
    chosen.dataset.picked = "true";
    chosen.setAttribute("aria-label", `Your card: ${card.name}`);
    stage.dataset.state = "revealed";
    await loadFace(chosen, card, pullSizes);
    chosen.classList.add("is-flipped");
    fillResult(card);
    result.hidden = false;
  };

  const revealDaily = async (deck: ServedCard[]) => {
    const card = deck[dailyIndex(today, deck.length)];
    if (!card) return;
    const ready = loadFace(dailyCard, card, "(min-width: 640px) 160px, 116px");
    await whenNear(dailyCard, "0px 0px -10% 0px", 0.75);
    await ready;
    dailyName.textContent = card.name;
    renderKeywords(dailyKeywords, card.keywords);
    dailyMessage.textContent = card.message;
    dailyCard.setAttribute("aria-label", `Today's card: ${card.name}`);
    await motion.flip(dailyCard);
    dailySkeleton.hidden = true;
    await motion.fadeIn([dailyText, dailyKeywords], 90);
  };

  void whenNear(section, "100% 0px").then(async () => {
    try {
      const deck = await loadDeck();
      await Promise.all([restorePull(deck), revealDaily(deck)]);
    } catch {
      failed();
    }
  });

  const riffle = async (round: number) => {
    await Promise.all(
      pullCards.map((card, index) => {
        const lift = index % 2 === round % 2 ? 20 : 1;
        return motion.path(
          card,
          [
            { transform: poseTransform(pilePose(index)), zIndex: index + 1 },
            { transform: poseTransform(riffledPose(index)), zIndex: index + 1, offset: 0.4 },
            { transform: poseTransform(riffledPose(index)), zIndex: lift + index, offset: 0.55 },
            { transform: poseTransform(pilePose(index)), zIndex: lift + index },
          ],
          { duration: 560, delay: index * 28, easing: easeInOut },
        );
      }),
    );
  };

  shuffle.disabled = false;

  shuffle.addEventListener("click", async () => {
    void loadDeck().catch(failed);
    shuffle.disabled = true;
    stage.dataset.state = "shuffling";
    void motion.swapText(hint, "Shuffling… keep your question in mind.");
    void motion.path(shuffleRow, [{ opacity: 1 }, { opacity: 0 }], { duration: 220, fill: "forwards" });
    await riffle(0);
    await riffle(1);

    const step = fanStep(stage.clientWidth, pullCards[0]?.offsetWidth ?? 152, pullCards.length);
    await Promise.all(
      pullCards.map((card, index) =>
        motion.move(card, fanPose(index, step, pullCards.length), {
          duration: 680,
          delay: index * 45,
          easing: easeOut,
        }),
      ),
    );
    shuffleRow.hidden = true;
    shuffle.hidden = true;
    stage.dataset.state = "ready";
    stage.dataset.step = String(step);
    for (const card of pullCards) card.disabled = false;
    void motion.swapText(hint, "Tap the card that calls to you.");
    pullCards.forEach((card, index) => {
      const lift = card.querySelector<HTMLElement>("[data-flip-lift]");
      if (!lift) return;
      void motion.path(
        lift,
        [{ transform: "translateY(0)" }, { transform: "translateY(-10px)" }, { transform: "translateY(0)" }],
        { duration: 520, delay: 120 + index * 70, easing: easeInOut },
      );
    });
  });

  for (const button of pullCards) {
    button.addEventListener("click", async () => {
      if (stage.dataset.state !== "ready") return;
      stage.dataset.state = "picked";
      button.dataset.picked = "true";
      for (const card of pullCards) card.disabled = true;
      try {
        const deck = await loadDeck();
        const daily = dailyIndex(today, deck.length);
        const card = deck[pullIndex(deck.length, daily)];
        if (!card) return;
        savePull(storage, { date: today, cardId: card.id });

        const step = Number(stage.dataset.step) || 48;
        const faceReady = loadFace(button, card, pullSizes);
        button.style.zIndex = "50";
        bringStageIntoView();
        void motion.swapText(hint, "Here is your card for today.");
        await Promise.all([
          ...settleOthers(button, step),
          motion.move(button, chosenPose, { duration: 640, easing: easeOut }),
          faceReady,
        ]);

        button.setAttribute("aria-label", `Your card: ${card.name}`);
        stage.dataset.state = "revealed";
        await motion.flip(button);
        fillResult(card);
        await revealResult();
        window.dispatchEvent(new CustomEvent("startarot:card-pulled", { detail: { cardName: card.name } }));
      } catch {
        failed();
      }
    });
  }

  share.addEventListener("click", async () => {
    if (!pulledCard || typeof navigator.share !== "function") return;
    try {
      await navigator.share({
        title: document.title,
        text: `I pulled ${pulledCard.name} on Star Tarot ✦ Pull yours:`,
        url: `${location.origin}/#cards`,
      });
    } catch {
      return;
    }
  });
}

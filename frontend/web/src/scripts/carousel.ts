import type PhotoSwipe from "photoswipe";

type ZoomItem = { src: string; width: number; height: number; alt: string; element: HTMLElement; msrc: string };

let photoSwipeModule: Promise<typeof PhotoSwipe> | undefined;

function loadPhotoSwipe(): Promise<typeof PhotoSwipe> {
  photoSwipeModule ??= Promise.all([import("photoswipe"), import("photoswipe/style.css")]).then(
    ([module]) => module.default,
  );
  return photoSwipeModule;
}

function zoomItems(buttons: HTMLButtonElement[]): ZoomItem[] {
  return buttons.map((button) => {
    const img = button.querySelector("img");
    return {
      src: button.dataset.src ?? "",
      width: Number(button.dataset.width),
      height: Number(button.dataset.height),
      alt: img?.alt ?? "",
      element: button,
      msrc: img?.currentSrc ?? "",
    };
  });
}

async function openZoom(buttons: HTMLButtonElement[], index: number) {
  const PhotoSwipeClass = await loadPhotoSwipe();
  const lightbox = new PhotoSwipeClass({
    dataSource: zoomItems(buttons),
    index,
    bgOpacity: 0.94,
    showHideAnimationType: "zoom",
    secondaryZoomLevel: 2,
    maxZoomLevel: 4,
    closeTitle: "Close",
    zoomTitle: "Zoom",
    arrowPrevTitle: "Previous",
    arrowNextTitle: "Next",
  });
  lightbox.init();
}

function initCarousel(root: HTMLElement) {
  const track = root.querySelector<HTMLElement>("[data-track]");
  const controls = root.querySelector<HTMLElement>("[data-controls]");
  const prev = root.querySelector<HTMLButtonElement>("[data-prev]");
  const next = root.querySelector<HTMLButtonElement>("[data-next]");
  if (!track || !controls || !prev || !next) return;

  const slides = [...track.querySelectorAll<HTMLElement>("[data-slide]")];
  const dots = [...root.querySelectorAll<HTMLButtonElement>("[data-dot]")];
  const zoomButtons = [...root.querySelectorAll<HTMLButtonElement>("[data-zoom]")];
  let active = 0;

  const nearestSlide = () => {
    const center = track.scrollLeft + track.clientWidth / 2;
    let best = 0;
    let bestDistance = Number.POSITIVE_INFINITY;
    slides.forEach((slide, index) => {
      const distance = Math.abs(slide.offsetLeft + slide.offsetWidth / 2 - center);
      if (distance < bestDistance) {
        best = index;
        bestDistance = distance;
      }
    });
    return best;
  };

  const render = () => {
    dots.forEach((dot, index) => {
      dot.setAttribute("aria-current", index === active ? "true" : "false");
    });
    prev.disabled = active === 0;
    next.disabled = active === slides.length - 1;
  };

  const goTo = (index: number) => {
    const slide = slides[Math.max(0, Math.min(slides.length - 1, index))];
    if (!slide) return;
    track.scrollTo({ left: slide.offsetLeft - (track.clientWidth - slide.offsetWidth) / 2, behavior: "smooth" });
  };

  const refreshControls = () => {
    const scrollable = track.scrollWidth > track.clientWidth + 2;
    controls.hidden = !scrollable;
  };

  let frame = 0;
  track.addEventListener(
    "scroll",
    () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        active = nearestSlide();
        render();
      });
    },
    { passive: true },
  );

  track.addEventListener("keydown", (event) => {
    if (event.key === "ArrowRight") {
      event.preventDefault();
      goTo(active + 1);
    }
    if (event.key === "ArrowLeft") {
      event.preventDefault();
      goTo(active - 1);
    }
  });

  prev.addEventListener("click", () => goTo(active - 1));
  next.addEventListener("click", () => goTo(active + 1));
  dots.forEach((dot, index) => {
    dot.addEventListener("click", () => goTo(index));
  });

  zoomButtons.forEach((button, index) => {
    button.addEventListener("click", () => {
      void openZoom(zoomButtons, index);
    });
    button.addEventListener("pointerenter", () => void loadPhotoSwipe(), { once: true });
  });

  new ResizeObserver(refreshControls).observe(track);
  refreshControls();
  render();
}

export function initCarousels() {
  for (const root of document.querySelectorAll<HTMLElement>("[data-carousel]")) initCarousel(root);
}

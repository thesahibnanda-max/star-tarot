type Fbq = ((...args: unknown[]) => void) & {
  callMethod?: (...args: unknown[]) => void;
  queue: unknown[][];
  push: Fbq;
  loaded: boolean;
  version: string;
};

declare global {
  interface Window {
    fbq?: Fbq;
    _fbq?: Fbq;
  }
}

function install(pixelId: string): Fbq {
  const fbq = ((...args: unknown[]) => {
    if (fbq.callMethod) fbq.callMethod(...args);
    else fbq.queue.push(args);
  }) as Fbq;
  fbq.push = fbq;
  fbq.loaded = true;
  fbq.version = "2.0";
  fbq.queue = [];
  window.fbq = fbq;
  window._fbq = fbq;

  const script = document.createElement("script");
  script.async = true;
  script.src = "https://connect.facebook.net/en_US/fbevents.js";
  document.head.append(script);

  fbq("init", pixelId);
  fbq("track", "PageView");
  return fbq;
}

const pixelId = document.querySelector<HTMLMetaElement>('meta[name="star-tarot:pixel"]')?.content ?? "";

if (/^\d{5,20}$/.test(pixelId) && !window.fbq) {
  const fbq = install(pixelId);
  window.addEventListener("startarot:lead", (event) => {
    fbq("track", "Lead", { content_name: event.detail.packageLabel, value: event.detail.value, currency: "INR" });
  });
  window.addEventListener("startarot:card-pulled", (event) => {
    fbq("track", "ViewContent", { content_name: event.detail.cardName, content_category: "card_pull" });
  });
}

export {};

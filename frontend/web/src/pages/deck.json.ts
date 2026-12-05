import { getImage } from "astro:assets";
import type { APIRoute } from "astro";
import { deck } from "../lib/deck";

const images = import.meta.glob<{ default: ImageMetadata }>("../assets/cards/*.jpg", { eager: true });

const widths = [240, 480];

async function imageFor(id: string) {
  const source = images[`../assets/cards/${id}.jpg`]?.default;
  if (!source) throw new Error(`deck.json: no image for card "${id}" in src/assets/cards`);

  const [avif, webp, jpg] = await Promise.all([
    getImage({ src: source, format: "avif", widths, quality: 50 }),
    getImage({ src: source, format: "webp", widths, quality: 60 }),
    getImage({ src: source, format: "jpg", width: 480, quality: 70 }),
  ]);

  return {
    avif: avif.srcSet.attribute,
    webp: webp.srcSet.attribute,
    jpg: jpg.src,
    width: source.width,
    height: source.height,
  };
}

export const GET: APIRoute = async () => {
  const cards = await Promise.all(deck.map(async (card) => ({ ...card, image: await imageFor(card.id) })));
  return new Response(JSON.stringify(cards), { headers: { "Content-Type": "application/json" } });
};

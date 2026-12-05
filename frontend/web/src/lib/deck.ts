import { z } from "zod";
import raw from "../generated/deck.json";

export const tarotCardSchema = z.object({
  id: z.string().regex(/^[a-z]+(-[a-z]+)*$/),
  name: z.string().min(1),
  arcana: z.enum(["major", "wands", "cups", "swords", "pentacles"]),
  keywords: z.array(z.string().min(1)).length(3),
  message: z.string().min(1),
});

export type TarotCard = z.infer<typeof tarotCardSchema>;

export const deck: TarotCard[] = z.array(tarotCardSchema).length(78).parse(raw);

export const cardImageSchema = z.object({
  avif: z.string().min(1),
  webp: z.string().min(1),
  jpg: z.string().min(1),
  width: z.number().int().positive(),
  height: z.number().int().positive(),
});

export const servedCardSchema = tarotCardSchema.extend({ image: cardImageSchema });
export const servedDeckSchema = z.array(servedCardSchema).min(2);

export type ServedCard = z.infer<typeof servedCardSchema>;

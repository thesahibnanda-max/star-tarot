import { z } from "zod";
import raw from "../generated/site.json";

const option = z.object({ id: z.string().min(1), label: z.string().min(1) });
const section = z.object({ heading: z.string().min(1), body: z.string().min(1) });

export const packageSchema = z.object({
  id: z.string().min(1),
  label: z.string().min(1),
  questions: z.number().int().min(1).max(5),
  price: z.number().int().positive(),
  first_time_only: z.boolean(),
  badge: z.string(),
  highlight: z.boolean(),
});

export const limitsSchema = z.object({
  question_min: z.number().int().positive(),
  question_max: z.number().int().positive(),
  details_max: z.number().int().positive(),
  name_max: z.number().int().positive(),
  min_fill_ms: z.number().int().nonnegative(),
});

export const siteSchema = z.object({
  brand_name: z.string().min(1),
  reader_name: z.string(),
  tagline: z.string().min(1),
  promise: z.string().min(1),
  hero_badge: z.string(),
  reply_time_promise: z.string().min(1),
  currency_symbol: z.string().min(1),
  seo: z.object({
    title: z.string().min(1),
    description: z.string().min(1),
    site_url: z.string(),
    og_image: z.string(),
  }),
  usps: z.array(
    z.object({
      icon: z.enum(["voice", "cards", "target", "lock", "star", "moon", "heart", "listen"]),
      title: z.string().min(1),
      text: z.string().min(1),
    }),
  ),
  steps: z.array(z.object({ title: z.string().min(1), text: z.string().min(1) })),
  packages: z.array(packageSchema).min(1),
  reading_types: z.array(option).min(1),
  languages: z.array(option).min(1),
  decks: z.array(z.object({ name: z.string().min(1), text: z.string().min(1) })),
  testimonials: z.array(z.object({ file: z.string().min(1), alt: z.string().min(1) })),
  contact: z.object({
    email: z.string(),
    linkedin: z.string(),
    instagram: z.string(),
    reddit: z.string(),
    whatsapp: z.string(),
  }),
  meta_pixel_id: z.string(),
  legal: z.object({
    privacy: z.array(section).min(1),
    disclaimer: z.array(section).min(1),
    form_disclaimer: z.string().min(1),
  }),
  limits: limitsSchema,
});

export type Site = z.infer<typeof siteSchema>;
export type Package = z.infer<typeof packageSchema>;
export type Limits = z.infer<typeof limitsSchema>;

export const site: Site = siteSchema.parse(raw);

export function formatPrice(price: number): string {
  return `${site.currency_symbol}${price}`;
}

export const lowestPrice = Math.min(...site.packages.map((pkg) => pkg.price));

export type ContactLink = { kind: keyof Site["contact"]; label: string; href: string };

export function contactLinks(contact: Site["contact"]): ContactLink[] {
  const links: ContactLink[] = [];
  if (contact.email) links.push({ kind: "email", label: contact.email, href: `mailto:${contact.email}` });
  if (contact.whatsapp) links.push({ kind: "whatsapp", label: "WhatsApp", href: `https://wa.me/${contact.whatsapp}` });
  if (contact.instagram) links.push({ kind: "instagram", label: "Instagram", href: contact.instagram });
  if (contact.linkedin) links.push({ kind: "linkedin", label: "LinkedIn", href: contact.linkedin });
  if (contact.reddit) links.push({ kind: "reddit", label: "Reddit", href: contact.reddit });
  return links;
}

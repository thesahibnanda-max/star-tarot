import { expect, test } from "@playwright/test";

test("deck.json serves all 78 cards and is always revalidated", async ({ request }) => {
  const response = await request.get("/deck.json");
  expect(response.ok()).toBe(true);
  expect(response.headers()["cache-control"]).toBe("no-cache");
  const cards = (await response.json()) as { id: string; image: { avif: string } }[];
  expect(cards).toHaveLength(78);
  expect(new Set(cards.map((card) => card.id)).size).toBe(78);
});

test("the hero offers a free card before booking", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Pull a free card first" }).click();
  await expect(page).toHaveURL(/#cards$/);
  await expect(page.getByRole("heading", { name: "What do the cards say today?" })).toBeInViewport();
});

test("today's card turns over by itself", async ({ page }) => {
  await page.goto("/#cards");
  const daily = page.locator("[data-daily-card]");
  await daily.scrollIntoViewIfNeeded();
  await expect(daily).toHaveClass(/is-flipped/);
  await expect(page.locator("[data-daily-name]")).not.toHaveText("Turning it over…");
  await expect(page.locator("[data-daily-keywords] li")).toHaveCount(3);
  await expect(page.locator("[data-daily-date]")).toHaveText(/^[A-Z][a-z]+day, \d{1,2} [A-Z][a-z]+$/);
});

test("pulling a card leads to the question, with nothing about the card in the form", async ({ page }) => {
  await page.goto("/#cards");
  await page.getByRole("button", { name: "Shuffle the deck" }).click();

  const second = page.locator("[data-pull-card='2']");
  await expect(second).toBeEnabled();
  await second.click();

  await expect(second).toHaveClass(/is-flipped/);
  const result = page.locator("[data-pull-result]");
  await expect(result).toBeVisible();
  await expect(second).toBeInViewport();
  const cardName = (await page.locator("[data-pull-name]").textContent())?.trim() ?? "";
  expect(cardName.length).toBeGreaterThan(3);
  await expect(page.locator("[data-pull-keywords] li")).toHaveCount(3);
  await expect(page.locator("[data-daily-name]")).not.toHaveText(cardName);

  await result.getByRole("button", { name: /Ask your question/ }).scrollIntoViewIfNeeded();
  await expect(page.locator("[data-sticky-bar]")).toHaveAttribute("data-visible", "false");
  await result.getByRole("button", { name: /Ask your question/ }).click();

  const sheet = page.locator("dialog[data-sheet]");
  await expect(sheet).toBeVisible();
  await expect(sheet.locator('input[name="package_id"][value="first_time"]')).toBeChecked();
  await expect(sheet.locator("[data-question-input]")).toHaveCount(1);
  await expect(sheet.locator("[data-question-input]")).toBeFocused();
  await expect(sheet.locator("[data-question-input]")).toBeInViewport();
  await expect(sheet.locator("[data-question-input]")).toHaveValue("");
  await expect(sheet.locator('textarea[name="details"]')).toHaveValue("");
  await expect(sheet.locator('select[name="reading_type"]')).toHaveValue("");
});

test("the same pull comes back for the rest of the day", async ({ page }) => {
  await page.goto("/#cards");
  await page.getByRole("button", { name: "Shuffle the deck" }).click();
  await page.locator("[data-pull-card='1']").click();
  await expect(page.locator("[data-pull-result]")).toBeVisible();
  const cardName = (await page.locator("[data-pull-name]").textContent())?.trim() ?? "";

  await page.reload();
  await page.locator("[data-pull]").scrollIntoViewIfNeeded();
  await expect(page.locator("[data-pull-hint]")).toHaveText(
    `Your card today is still ${cardName}. A new pull unlocks tomorrow.`,
  );
  await expect(page.getByRole("button", { name: "Shuffle the deck" })).toBeHidden();
  await expect(page.locator("[data-pull-name]")).toHaveText(cardName);
});

test("the page never scrolls sideways", async ({ page }) => {
  await page.goto("/");
  await page.locator("[data-cards]").scrollIntoViewIfNeeded();
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
});

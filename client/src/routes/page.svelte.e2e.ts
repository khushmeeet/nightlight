import { expect, test } from '@playwright/test';

// These run against the built app with no Nightlight server behind it,
// so they cover what a visitor sees before any API call succeeds.

test('a first visit opens the welcome page', async ({ page }) => {
	await page.goto('/');
	await expect(page).toHaveURL(/\/welcome$/);
	await expect(page.getByRole('heading', { level: 1, name: 'Nightlight' })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Sign in' }).first()).toBeVisible();
});

test('the privacy page lists what is kept', async ({ page }) => {
	await page.goto('/privacy');
	await expect(page.getByRole('heading', { level: 1, name: 'Privacy' })).toBeVisible();
	await expect(page.getByRole('table', { name: 'What we keep' })).toBeVisible();
});

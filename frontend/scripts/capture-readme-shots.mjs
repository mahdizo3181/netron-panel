import { chromium } from 'playwright';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import fs from 'node:fs';

// Requires PANEL_URL, PANEL_USER, PANEL_PASS — never commit credentials.
const __dirname = path.dirname(fileURLToPath(import.meta.url));
const outDir = path.resolve(__dirname, '../../media');
const base = process.env.PANEL_URL;
const user = process.env.PANEL_USER;
const pass = process.env.PANEL_PASS;
if (!base || !user || !pass) {
  console.error('Set PANEL_URL, PANEL_USER, and PANEL_PASS');
  process.exit(1);
}

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });

async function shot(name) {
  await page.waitForTimeout(700);
  const file = path.join(outDir, name);
  await page.screenshot({ path: file, fullPage: false });
  const size = fs.statSync(file).size;
  if (size < 20000) {
    throw new Error(`${name} too small (${size}) url=${page.url()}`);
  }
  console.log('wrote', name, size);
}

await page.goto(`${base}/`, { waitUntil: 'networkidle' });
await page.waitForSelector('input[type="password"]', { timeout: 20000 });
await page.locator('input[autocomplete="username"], input[type="text"]').first().fill(user);
await page.locator('input[type="password"]').first().fill(pass);
await page.locator('button[type="submit"]').first().click();
await page.waitForURL(/\/panel\/?/, { timeout: 20000 });
await page.waitForTimeout(1000);

await page.goto(`${base}/panel/`, { waitUntil: 'networkidle' });
await shot('01-overview-light.png');

await page.goto(`${base}/panel/admins`, { waitUntil: 'networkidle' });
await shot('09-admins-light.png');

await page.goto(`${base}/panel/admin-roles`, { waitUntil: 'networkidle' });
await shot('10-admin-roles-light.png');

await page.goto(`${base}/panel/settings#security`, { waitUntil: 'networkidle' });
await page.waitForTimeout(1000);
const twoFactorTab = page.getByRole('tab', { name: /two-factor|2fa|authenticator/i });
if ((await twoFactorTab.count()) > 0) {
  await twoFactorTab.first().click();
  await page.waitForTimeout(800);
}
await shot('11-security-2fa-light.png');

await page.goto(`${base}/panel/inbounds`, { waitUntil: 'networkidle' });
const addBtn = page.getByRole('button', { name: /add inbound|افزودن اینباند/i });
if ((await addBtn.count()) > 0) {
  await addBtn.first().click();
  await page.waitForTimeout(1200);
}
await shot('02-add-inbound-light.png');
await page.keyboard.press('Escape').catch(() => {});

await page.goto(`${base}/panel/clients`, { waitUntil: 'networkidle' });
await shot('03-add-client-light.png');

await browser.close();

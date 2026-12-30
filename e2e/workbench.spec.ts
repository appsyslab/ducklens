import { expect, test, type Page } from '@playwright/test';

const E2E_EMAIL = process.env.E2E_EMAIL ?? '';
const E2E_PASSWORD = process.env.E2E_PASSWORD ?? '';

/**
 * Ensures the browser session is authenticated and lands on /workbench.
 *
 * - If already on /workbench, returns immediately.
 * - If E2E_EMAIL and E2E_PASSWORD are provided, signs in via /login.
 * - Otherwise registers a disposable smoke user via /register when registration is enabled.
 */
async function ensureWorkbenchSession(page: Page): Promise<void> {
  await page.goto('/workbench');

  if (page.url().includes('/workbench')) {
    await expect(page.getByText('ENGINE ONLINE').or(page.getByRole('button', { name: 'Run SQL' }))).toBeVisible();
    return;
  }

  if (E2E_EMAIL && E2E_PASSWORD) {
    await page.goto('/login');
    await expect(page.getByRole('heading', { name: 'Sign In to Your Workspace' })).toBeVisible();
    await page.getByPlaceholder('you@company.com').fill(E2E_EMAIL);
    await page.getByPlaceholder('••••••••').fill(E2E_PASSWORD);
    await page.getByRole('button', { name: 'Enter Workbench' }).click();
    await page.waitForURL('**/workbench');
    return;
  }

  await page.goto('/register');
  await expect(page.getByRole('heading', { name: 'Create Your Workspace' })).toBeVisible();
  const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
  await page.getByPlaceholder('Ada Lovelace').fill('Playwright Smoke');
  await page.getByPlaceholder('you@company.com').fill(`e2e-${suffix}@example.test`);
  await page.getByPlaceholder('At least 8 characters').fill('smoke-pass-1234');
  await page.getByPlaceholder('Repeat password').fill('smoke-pass-1234');
  await page.getByRole('button', { name: 'Create Workspace' }).click();
  await page.waitForURL('**/workbench');
}

test.describe('DuckLens Workbench E2E Smoke Suite', () => {
  test('renders login and register pages', async ({ page }) => {
    await page.goto('/login');
    await expect(page.getByRole('heading', { name: 'Sign In to Your Workspace' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Enter Workbench' })).toBeVisible();

    const registerLink = page.getByRole('link', { name: 'Initialize workspace' });
    if (await registerLink.isVisible()) {
      await registerLink.click();
      await page.waitForURL('**/register');
      await expect(page.getByRole('heading', { name: 'Create Your Workspace' })).toBeVisible();
      await expect(page.getByRole('button', { name: 'Create Workspace' })).toBeVisible();
    }
  });

  test('loads workbench and exercises core smoke flows', async ({ page }) => {
    await ensureWorkbenchSession(page);

    // 1. Workbench core chrome is visible
    await expect(page.getByRole('button', { name: 'Run SQL' })).toBeVisible();

    // 2. Drag-and-drop overlay appears on file dragenter and dismisses on dragleave
    await page.evaluate(() => {
      const dt = new DataTransfer();
      dt.items.add(new File(['id,name\n1,alice\n'], 'drop.csv', { type: 'text/csv' }));
      window.dispatchEvent(new DragEvent('dragenter', { bubbles: true, cancelable: true, dataTransfer: dt }));
    });
    const overlay = page.getByTestId('file-drop-overlay');
    await expect(overlay).toBeVisible();
    await expect(overlay.getByText('Drop to Register & Preview')).toBeVisible();

    await page.evaluate(() => {
      window.dispatchEvent(new DragEvent('dragleave', { bubbles: true, cancelable: true }));
    });
    await expect(overlay).toBeHidden();

    // 3. Instant Run toggle flips aria-pressed state
    const instantRunBtn = page.getByRole('button', { name: 'Instant Run' });
    await expect(instantRunBtn).toBeVisible();
    const initialPressed = await instantRunBtn.getAttribute('aria-pressed');
    await instantRunBtn.click();
    await expect(instantRunBtn).toHaveAttribute('aria-pressed', initialPressed === 'true' ? 'false' : 'true');
    // Restore original toggle state
    await instantRunBtn.click();
    await expect(instantRunBtn).toHaveAttribute('aria-pressed', initialPressed ?? 'false');

    // 4. TerminalDrawer toggle and .help / .tables meta-commands
    await page.getByRole('button', { name: 'Open Terminal' }).click();
    const terminal = page.getByRole('region', { name: 'DuckDB Terminal' });
    await expect(terminal).toBeVisible();

    const termInput = terminal.getByLabel('Terminal command input');
    await termInput.fill('.help');
    await termInput.press('Enter');
    await expect(terminal.getByText('DuckLens Embedded SQL / CLI Terminal')).toBeVisible();

    await termInput.fill('.tables');
    await termInput.press('Enter');
    await expect(terminal.getByText('.tables').first()).toBeVisible();

    await terminal.getByRole('button', { name: 'Close terminal' }).click();
    await expect(terminal).toBeHidden();

    // 5. Data Contracts tab renders ODCS v3 editor and action buttons
    await page.getByRole('button', { name: /Contracts/ }).click();
    await expect(page.getByText('ODCS v3 Contract YAML')).toBeVisible();
    await expect(page.getByPlaceholder('Contract name (e.g. orders-daily)')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Run Checks' })).toBeVisible();

    // 6. AI Analyst drawer opens and supports provider configuration
    await page.getByRole('button', { name: /AI Analyst/ }).click();
    const aiDialog = page.getByRole('dialog', { name: 'AI Data Analyst' });
    await expect(aiDialog).toBeVisible();
    await expect(aiDialog.getByText('Local loopback only · zero external egress')).toBeVisible();

    await aiDialog.getByRole('button', { name: 'AI provider settings' }).click();
    await expect(aiDialog.getByText('Base URL')).toBeVisible();
    await expect(aiDialog.getByText('Model')).toBeVisible();

    await aiDialog.getByRole('button', { name: 'llama.cpp' }).click();
    await expect(aiDialog.getByText('Local loopback only · zero external egress')).toBeVisible();

    await aiDialog.getByRole('button', { name: 'BYOK' }).click();
    await expect(aiDialog.getByText('BYOK active · schema only (row data withheld)')).toBeVisible();
    await expect(aiDialog.getByText('API Key (memory only)')).toBeVisible();

    await aiDialog.getByRole('button', { name: 'Ollama' }).click();
    await aiDialog.getByRole('button', { name: 'Close AI Analyst' }).click();
    await expect(aiDialog).toBeHidden();
  });
});

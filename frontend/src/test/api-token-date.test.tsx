import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';

import type { AllSetting } from '@/models/setting';
import SecurityTab from '@/pages/settings/SecurityTab';
import { HttpUtil } from '@/utils';

function renderSecurityTab() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return render(
    <SecurityTab allSetting={{} as AllSetting} updateSetting={vi.fn()} saveSetting={vi.fn()} />,
    { wrapper },
  );
}

describe('API token creation date', () => {
  it('renders both API seconds and legacy millisecond timestamps', async () => {
    vi.spyOn(HttpUtil, 'get').mockImplementation(async (url: string) => {
      if (url.includes('/admins/current')) {
        return {
          success: true,
          msg: '',
          obj: {
            id: 1,
            username: 'owner',
            status: 'active',
            roleId: 1,
            dataLimit: 0,
            usedBytes: 0,
            twoFactorEnable: false,
            role: {
              id: 1,
              name: 'owner',
              slug: 'owner',
              ownerRole: true,
              permissions: {},
            },
          },
        };
      }
      return {
        success: true,
        msg: '',
        obj: [
          {
            id: 2,
            name: 'seconds-token',
            enabled: true,
            createdAt: 1782485394,
            scope: 'node-sync',
            expiresAt: 0,
          },
          {
            id: 3,
            name: 'legacy-milliseconds-token',
            enabled: true,
            createdAt: 1782485394270,
            scope: 'node-admin',
            expiresAt: 0,
          },
        ],
      };
    });

    renderSecurityTab();
    fireEvent.click(screen.getByRole('tab', { name: /API Token/ }));

    expect(await screen.findByText('seconds-token')).toBeTruthy();
    expect(screen.getByText('legacy-milliseconds-token')).toBeTruthy();
    expect(screen.getAllByText(/2026/)).toHaveLength(2);
    expect(screen.getByText('Node synchronization')).toBeTruthy();
    expect(screen.getByText('Node administrator')).toBeTruthy();
  });

  it('creates a token with the selected scope', async () => {
    vi.spyOn(HttpUtil, 'get').mockImplementation(async (url: string) => {
      if (url.includes('/admins/current')) {
        return {
          success: true,
          msg: '',
          obj: {
            id: 1,
            username: 'owner',
            status: 'active',
            roleId: 1,
            dataLimit: 0,
            usedBytes: 0,
            twoFactorEnable: false,
            role: {
              id: 1,
              name: 'owner',
              slug: 'owner',
              ownerRole: true,
              permissions: {},
            },
          },
        };
      }
      return { success: true, msg: '', obj: [] };
    });
    const post = vi.spyOn(HttpUtil, 'post').mockResolvedValue({
      success: true,
      msg: '',
      obj: { token: 'created-token' },
    });

    renderSecurityTab();
    fireEvent.click(screen.getByRole('tab', { name: /API Token/ }));
    fireEvent.click(await screen.findByRole('button', { name: /New token/ }));
    fireEvent.change(screen.getByPlaceholderText('e.g. central-panel-a'), {
      target: { value: 'central-node' },
    });

    const scope = screen.getByRole('combobox', { name: 'Scope' });
    fireEvent.mouseDown(scope.closest('.ant-select') ?? scope);
    const option = Array.from(document.querySelectorAll('.ant-select-item-option')).find(
      (item) => item.textContent === 'Node administrator',
    );
    if (!option) throw new Error('Node administrator option not found');
    fireEvent.click(option);
    expect(
      screen.getByText(
        'Includes node synchronization permissions and can also start panel software updates.',
      ),
    ).toBeTruthy();

    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Confirm' }));
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith('/panel/api/setting/apiTokens/create', {
        name: 'central-node',
        scope: 'node-admin',
      }),
    );
  });
});

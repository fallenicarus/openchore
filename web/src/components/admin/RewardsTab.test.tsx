// @vitest-environment jsdom
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18n from '../../i18n';
import { api } from '../../api';
import type { Reward, User } from '../../types';
import { RewardsTab } from './RewardsTab';

const users = [{ id: 1, name: 'Ava', role: 'child' }, { id: 2, name: 'Ben', role: 'child' }] as User[];
const reward = (o: Partial<Reward> = {}): Reward => ({
  id: 5, name: 'Movie', description: '', cost: 10, effective_cost: 10, active: true, shareable: false,
  created_by: 1, created_at: '', ...o,
});

beforeAll(async () => {
  if (!i18n.isInitialized) await i18n.init();
  await i18n.changeLanguage('en');
});
beforeEach(() => {
  vi.spyOn(api.streaks, 'listRewards').mockResolvedValue([]);
  vi.spyOn(api.users, 'list').mockResolvedValue(users);
  vi.spyOn(api.rewards, 'setAssignments').mockResolvedValue(undefined as never);
  vi.spyOn(api.rewards, 'update').mockResolvedValue(reward());
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

async function show(r: Reward) {
  vi.spyOn(api.rewards, 'listAll').mockResolvedValue([r]);
  render(<RewardsTab />);
  await screen.findByText('Movie');
}
const openPeople = () => userEvent.click(document.querySelector('button[aria-expanded]') as HTMLElement);
const box = (name: string) => screen.getByRole('checkbox', { name: new RegExp(name) }) as HTMLInputElement;
const save = () => screen.getByRole('button', { name: /Save Assignments/ }) as HTMLButtonElement;

describe('who can get a reward', () => {
  it('shows everyone ticked when it is open to everyone', async () => {
    await show(reward());
    await openPeople();
    expect(box('Ava').checked && box('Ben').checked).toBe(true);
    await userEvent.click(box('Ben'));
    await userEvent.click(save());
    expect(api.rewards.setAssignments).toHaveBeenCalledWith(5, [{ user_id: 1, custom_cost: undefined }]);
  });

  it('refuses to save with nobody ticked', async () => {
    await show(reward({ assignments: [{ id: 1, reward_id: 5, user_id: 1 }] }));
    await openPeople();
    expect(box('Ben').checked).toBe(false);
    await userEvent.click(box('Ava'));
    expect(screen.getByRole('alert').textContent).toMatch(/at least one person/);
    expect(save().disabled).toBe(true);
  });

  it('refuses a price below 1', async () => {
    await show(reward());
    await openPeople();
    await userEvent.type(screen.getByLabelText('Price for Ava'), '-5');
    expect(save().disabled).toBe(true);
    expect(screen.getByRole('alert').textContent).toMatch(/at least 1 point/);
  });
});

describe('editing a reward', () => {
  it('clears the stock and leaves a hidden reward hidden', async () => {
    await show(reward({ active: false, stock: 3 }));
    await userEvent.click(screen.getByRole('button', { name: 'Edit reward' }));
    const form = document.querySelector('form') as HTMLFormElement;
    await userEvent.clear(within(form).getByLabelText(/Stock/));
    await userEvent.click(within(form).getByRole('button', { name: /Update/ }));
    await waitFor(() => expect(api.rewards.update).toHaveBeenCalled());
    expect(vi.mocked(api.rewards.update).mock.calls[0][1]).toMatchObject({ stock: null, active: false });
  });
});

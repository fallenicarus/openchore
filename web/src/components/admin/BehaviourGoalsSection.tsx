// Settings → Behaviour points: each person's daily target and bonus, whether
// chore points count toward it, and what the wall shows next to their name.
import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, APIError } from '../../api';
import type { BehaviourGoal, User } from '../../types';
import { Icon } from '../../design';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

const OFF: Omit<BehaviourGoal, 'user_id'> = { target: 0, bonus: 0, include_chores: false, wall_mode: 'hidden' };

export const BehaviourGoalsSection: React.FC = () => {
  const { t } = useTranslation();
  const k = (key: string, o: Record<string, string> = {}) => t(`admin.settingsTab.behaviourGoals.${key}`, o);
  const [users, setUsers] = useState<User[]>([]);
  const [goals, setGoals] = useState<Record<number, BehaviourGoal>>({});
  // What is typed in the number boxes until it is saved on leaving the box.
  const [typed, setTyped] = useState<Record<string, string>>({});
  const [message, setMessage] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    const [u, g] = await Promise.all([api.users.list(), api.behaviourGoals.list()]);
    setUsers(u.filter((x) => !x.paused));
    setGoals(Object.fromEntries(g.map((x) => [x.user_id, x])));
    setTyped({});
  }, []);

  useEffect(() => { load().catch(() => {}); }, [load]);

  const change = async (id: number, c: Partial<Omit<BehaviourGoal, 'user_id'>>) => {
    setBusy(true);
    setMessage(null);
    try {
      await api.behaviourGoals.set(id, c);
      await load();
      setMessage({ type: 'success', text: k('saved') });
    } catch (e) {
      setMessage({ type: 'error', text: e instanceof APIError ? e.message : k('failed') });
      await load().catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const number = (u: User, field: 'target' | 'bonus') => {
    const key = `${u.id}:${field}`;
    const saved = (goals[u.id] ?? OFF)[field];
    return (
      <input
        className={ui.input}
        type="number"
        inputMode="numeric"
        min={0}
        max={1000}
        step={1}
        disabled={busy}
        value={typed[key] ?? String(saved)}
        aria-label={k(field === 'target' ? 'targetFor' : 'bonusFor', { name: u.name })}
        onChange={(e) => setTyped((x) => ({ ...x, [key]: e.target.value }))}
        onBlur={() => {
          if (typed[key] === undefined) return;
          const n = Number(typed[key]);
          if (!Number.isInteger(n) || n < 0 || n > 1000) {
            setMessage({ type: 'error', text: k('failed') });
            setTyped((x) => { const { [key]: _drop, ...rest } = x; return rest; });
            return;
          }
          if (n !== saved) void change(u.id, { [field]: n });
          else setTyped((x) => { const { [key]: _drop, ...rest } = x; return rest; });
        }}
      />
    );
  };

  if (users.length === 0) return null;

  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-behaviour-goals">
      <h3 className={ui.sectionTitle} id="settings-behaviour-goals"><Icon name="screen" /> {k('title')}</h3>
      <p className={ui.sectionDesc}>{k('description')}</p>
      {users.map((u) => {
        const g = goals[u.id] ?? { user_id: u.id, ...OFF };
        return (
          <fieldset key={u.id} className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }} data-testid={`goal-${u.id}`}>
            <legend className={ui.label}>{u.name}</legend>
            <label className={ui.field}>
              <span className={ui.label}>{k('onWall')}</span>
              <select
                className={ui.input}
                disabled={busy}
                value={g.wall_mode}
                aria-label={k('wallFor', { name: u.name })}
                onChange={(e) => change(u.id, { wall_mode: e.target.value as BehaviourGoal['wall_mode'] })}
              >
                <option value="hidden">{k('wallHidden')}</option>
                <option value="net">{k('wallNet')}</option>
                <option value="positive">{k('wallPositive')}</option>
              </select>
            </label>
            <label className={ui.field}>
              <span className={ui.label}>{k('target')}</span>
              {number(u, 'target')}
            </label>
            <label className={ui.field}>
              <span className={ui.label}>{k('bonus')}</span>
              {number(u, 'bonus')}
            </label>
            <label className={ui.check}>
              <input
                type="checkbox"
                checked={g.include_chores}
                disabled={busy}
                aria-label={k('choresFor', { name: u.name })}
                onChange={(e) => change(u.id, { include_chores: e.target.checked })}
              />
              <span className={ui.checkLabel}>{k('chores')}</span>
            </label>
          </fieldset>
        );
      })}
      <span className={ui.help}>{k('help')}</span>
      <FormMessage msg={message} />
    </section>
  );
};

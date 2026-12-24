import type {
  Holiday, HolidayInput, CalendarFeed, CalendarFeedInput, CalendarView, User, ProfileReward, PersonColor, AuthSession, AuthProvider, LinkedIdentity, ScheduledChore, Chore, ChoreSchedule, PossiblePoints, OwnChore, OwnChoreInput, PointsData, PointBalance, PendingCompletion, Reward, RewardRedemption, RewardCommitment, SharedCommitmentPool, RedemptionHistory, UserStreakData, StreakRewardItem, ChoreTrigger, Webhook, WebhookDelivery, UserDecayConfig, APIToken, AIStatus, AIReviewResult, AIConfig, AIConnectionUpdate, AdminAuthConfig, AuthProviderInput, SignInOptions, Farm, Pet, PetItem, PetPick, PetSpecies, PetNewRules, PetJoyPick, PetFreeItem, Leaderboard, FriendFarm, FriendGift, FriendLink, FriendsSettings, GoalCelebration, Behaviour, BehaviourRequest, DisplaySettings, PointTransaction, WallAI, WallAIRun, WallAIStatus, WallRegenerateResult, WallPrefs, BehaviourGoal, BehaviourToday, BonusStatus } from './types';

const API_BASE = '/api';

// Resize images client-side before uploading to avoid Nginx body size limits
// and reduce upload time on mobile. Returns a JPEG file ≤ maxDim on longest side.
function resizeImage(file: File, maxDim: number): Promise<File> {
  return new Promise((resolve) => {
    // Skip if already small enough (< 500KB)
    if (file.size < 500_000) {
      resolve(file);
      return;
    }
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(img.src);
      const { width, height } = img;
      if (width <= maxDim && height <= maxDim) {
        resolve(file);
        return;
      }
      const scale = maxDim / Math.max(width, height);
      const canvas = document.createElement('canvas');
      canvas.width = Math.round(width * scale);
      canvas.height = Math.round(height * scale);
      const ctx = canvas.getContext('2d')!;
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
      canvas.toBlob(
        (blob) => {
          resolve(new File([blob!], file.name.replace(/\.\w+$/, '.jpg'), { type: 'image/jpeg' }));
        },
        'image/jpeg',
        0.85,
      );
    };
    img.onerror = () => resolve(file); // fallback to original on error
    img.src = URL.createObjectURL(file);
  });
}

export class APIError extends Error {
  status: number;
  data: any;
  constructor(message: string, status: number, data: any) {
    super(message);
    this.name = 'APIError';
    this.status = status;
    this.data = data;
  }
}

// Sessions ride on an HttpOnly cookie set by the server, so requests carry
// no identity headers. The one exception is the photo-upload page opened from
// a QR code on another device: it authenticates with a short-lived,
// single-chore token passed in the link.
let bearerOverride: string | null = null;
export function setBearerToken(token: string | null) {
  bearerOverride = token;
}

// Fired when the server says the session is gone (expired, revoked, signed
// out elsewhere) so the app can return to the profile picker.
export const SESSION_EXPIRED_EVENT = 'openchore:session-expired';

/** The server wants the person's PIN before it does something (X-Profile-Pin). */
export interface PinChallenge {
  length?: number;
  pictures: boolean;
  /** Sends the request again with this PIN; true when the PIN was wrong. */
  attempt: (pin: string) => Promise<boolean>;
  cancel: () => void;
}
let pinPrompt: ((c: PinChallenge) => void) | null = null;
/** PinGate registers here to ask for the PIN; returns how to unregister. */
export function registerPinPrompt(prompt: (c: PinChallenge) => void): () => void {
  pinPrompt = prompt;
  return () => { if (pinPrompt === prompt) pinPrompt = null; };
}

const errorCode = (e: unknown) => (e instanceof APIError ? e.data?.code : undefined);

// Sends a request; if it needs the person's PIN, asks for it and sends it
// again. Cancelling fails with the server's "pin_required" answer.
export async function withPin<T>(send: (headers: Record<string, string>) => Promise<T>): Promise<T> {
  try {
    return await send({});
  } catch (e) {
    const prompt = pinPrompt;
    if (errorCode(e) !== 'pin_required' || !prompt) throw e;
    const { pin_length, pin_pictures } = (e as APIError).data;
    return new Promise<T>((resolve, reject) => prompt({
      length: pin_length || undefined,
      pictures: !!pin_pictures,
      attempt: async (pin) => {
        try {
          resolve(await send({ 'X-Profile-Pin': pin }));
        } catch (again) {
          if (errorCode(again) === 'incorrect_pin') return true;
          reject(again);
        }
        return false;
      },
      cancel: () => reject(e),
    }));
  }
}

function fetchWithAuth<T>(path: string, options: RequestInit = {}, skipContentType = false): Promise<T> {
  return withPin((pin) => fetchSession<T>(path, { ...options, headers: { ...options.headers as Record<string, string>, ...pin } }, skipContentType));
}

async function fetchSession<T>(path: string, options: RequestInit = {}, skipContentType = false): Promise<T> {
  const headers: Record<string, string> = {
    ...(skipContentType ? {} : { 'Content-Type': 'application/json' }),
    ...(bearerOverride ? { Authorization: `Bearer ${bearerOverride}` } : {}),
    ...options.headers as Record<string, string>,
  };

  const resp = await fetch(`${API_BASE}${path}`, { ...options, headers, credentials: 'same-origin' });
  if (resp.status === 401 && !bearerOverride) {
    window.dispatchEvent(new Event(SESSION_EXPIRED_EVENT));
  }
  if (!resp.ok) {
    const err = await resp.json().catch(() => ({ error: 'Unknown error' }));
    throw new APIError(err.error || `HTTP error! status: ${resp.status}`, resp.status, err);
  }
  if (resp.status === 204) return {} as T;
  return resp.json();
}

async function fetchPublic<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...options.headers as Record<string, string>,
  };
  const resp = await fetch(`${API_BASE}${path}`, { ...options, headers, credentials: 'same-origin' });
  if (!resp.ok) {
    const err = await resp.json().catch(() => ({ error: 'Unknown error' }));
    throw new APIError(err.error || `HTTP error! status: ${resp.status}`, resp.status, err);
  }
  if (resp.status === 204) return {} as T;
  return resp.json();
}

// Public, read-only per-user data (chores, points, streak) for the wall
// display, which shows everyone without anyone signing in.
export function fetchPublicUserData<T>(path: string): Promise<T> {
  return fetchPublic<T>(path);
}

export interface LoginRequest {
  user_id: number;
  pin?: string;
  legacy_passcode?: string;
  new_pin?: string;
}

export const api = {
  auth: {
    login: (req: LoginRequest) =>
      fetchPublic<AuthSession>('/auth/login', { method: 'POST', body: JSON.stringify(req) }),
    logout: () => fetchPublic('/auth/logout', { method: 'POST' }),
    logoutEverywhere: () => fetchWithAuth('/auth/logout-everywhere', { method: 'POST' }),
    me: () => fetchPublic<AuthSession>('/auth/me'),
    providers: () => fetchPublic<AuthProvider[]>('/auth/providers'),
    options: () => fetchPublic<SignInOptions>('/auth/options'),
    uploadLink: (scheduleId: number) =>
      fetchWithAuth<{ token: string; expires_at: string }>('/auth/upload-link', {
        method: 'POST',
        body: JSON.stringify({ schedule_id: scheduleId }),
      }),
    // Full-page navigations: the provider redirects back to the app.
    oidcLoginURL: (providerId: string, userId?: number, returnPath?: string) =>
      `${API_BASE}/auth/oidc/${encodeURIComponent(providerId)}/start?mode=login` +
      (userId ? `&user_id=${userId}` : '') +
      (returnPath ? `&return=${encodeURIComponent(returnPath)}` : ''),
    oidcLinkURL: (providerId: string, returnPath: string) =>
      `${API_BASE}/auth/oidc/${encodeURIComponent(providerId)}/start?mode=link&return=${encodeURIComponent(returnPath)}`,
    identities: (userId: number) => fetchWithAuth<LinkedIdentity[]>(`/users/${userId}/identities`),
    unlink: (userId: number, identityId: number) =>
      fetchWithAuth(`/users/${userId}/identities/${identityId}`, { method: 'DELETE' }),
  },
  users: {
    list: () => fetchPublic<User[]>('/users'),
    get: (id: number) => fetchPublic<User>(`/users/${id}`),
    create: (data: Partial<User>) => fetchWithAuth<User>('/users', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
    update: (id: number, data: Partial<User>) => fetchWithAuth<User>(`/users/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    }),
    delete: (id: number) => fetchWithAuth(`/users/${id}`, { method: 'DELETE' }),
    updateTheme: (id: number, theme: string) =>
      fetchWithAuth<User>(`/users/${id}/theme`, {
        method: 'PUT',
        body: JSON.stringify({ theme }),
      }),
    updateAvatar: (id: number, avatar_url: string) =>
      fetchWithAuth<User>(`/users/${id}/avatar`, {
        method: 'PUT',
        body: JSON.stringify({ avatar_url }),
      }),
    /** Parents only. The photo is already cropped square and shrunk. */
    setPhoto: (id: number, photo: Blob) => {
      const formData = new FormData();
      formData.append('photo', photo, 'photo.jpg');
      return fetchWithAuth<User>(`/users/${id}/photo`, { method: 'PUT', body: formData }, true);
    },
    removePhoto: (id: number) => fetchWithAuth<User>(`/users/${id}/photo`, { method: 'DELETE' }),
    updateLineColor: (id: number, line_color: string) =>
      fetchWithAuth<User>(`/users/${id}/line-color`, {
        method: 'PUT',
        body: JSON.stringify({ line_color }),
      }),
    updateColor: (id: number, color: PersonColor) =>
      fetchWithAuth<User>(`/users/${id}/color`, {
        method: 'PUT',
        body: JSON.stringify({ color }),
      }),
    setPin: (id: number, newPin: string, currentPin?: string, pictures = false) =>
      fetchWithAuth<{ has_pin: boolean; pin_length: number; pin_pictures: boolean }>(`/users/${id}/pin`, {
        method: 'PUT',
        body: JSON.stringify({ new_pin: newPin, current_pin: currentPin ?? '', pictures }),
      }),
    clearPin: (id: number, currentPin?: string) =>
      fetchWithAuth<{ has_pin: boolean }>(`/users/${id}/pin`, {
        method: 'DELETE',
        body: JSON.stringify({ current_pin: currentPin ?? '' }),
      }),
    pause: (id: number) =>
      fetchWithAuth<User>(`/users/${id}/pause`, { method: 'PUT' }),
    unpause: (id: number) =>
      fetchWithAuth<User>(`/users/${id}/unpause`, { method: 'PUT' }),
    getChores: (id: number, view: 'daily' | 'weekly', date: string) =>
      fetchWithAuth<ScheduledChore[]>(`/users/${id}/chores?view=${view}&date=${date}`),
  },
  /** The signed-in person's own tasks (Optional, 0 points). */
  ownChores: {
    list: () => fetchWithAuth<OwnChore[]>('/me/chores'),
    create: (data: OwnChoreInput) => fetchWithAuth<OwnChore>('/me/chores', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
    update: (id: number, data: OwnChoreInput) => fetchWithAuth<OwnChore>(`/me/chores/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    }),
    delete: (id: number) => fetchWithAuth(`/me/chores/${id}`, { method: 'DELETE' }),
  },
  chores: {
    list: () => fetchWithAuth<Chore[]>('/chores'),
    get: (id: number) => fetchWithAuth<Chore>(`/chores/${id}`),
    create: (data: Partial<Chore>) => fetchWithAuth<Chore>('/chores', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
    update: (id: number, data: Partial<Chore>) => fetchWithAuth<Chore>(`/chores/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    }),
    delete: (id: number) => fetchWithAuth(`/chores/${id}`, { method: 'DELETE' }),
    complete: (scheduleId: number, date: string, photoUrl?: string, opts?: { skipPhoto?: boolean }) =>
      fetchWithAuth(`/schedules/${scheduleId}/complete`, {
        method: 'POST',
        body: JSON.stringify({ completion_date: date, photo_url: photoUrl, skip_photo: opts?.skipPhoto || undefined }),
      }),
    uncomplete: (scheduleId: number, date: string) =>
      fetchWithAuth(`/schedules/${scheduleId}/complete?date=${date}`, {
        method: 'DELETE',
      }),
    upload: async (file: File) => {
      const resized = await resizeImage(file, 1280);
      const formData = new FormData();
      formData.append('photo', resized);
      return fetchWithAuth<{ url: string }>('/upload', {
        method: 'POST',
        body: formData,
      }, true);
    },
    attachPhoto: (completionId: number, photoUrl: string) =>
      fetchWithAuth(`/completions/${completionId}/photo`, {
        method: 'PUT',
        body: JSON.stringify({ photo_url: photoUrl }),
      }),
    listPending: () => fetchWithAuth<PendingCompletion[]>('/completions/pending'),
    approve: (completionId: number) => fetchWithAuth(`/completions/${completionId}/approve`, { method: 'POST' }),
    reject: (completionId: number) => fetchWithAuth(`/completions/${completionId}/reject`, { method: 'POST' }),
    excuse: (scheduleId: number, date: string, reason?: string) =>
      fetchWithAuth(`/schedules/${scheduleId}/excuse`, {
        method: 'POST',
        body: JSON.stringify({ date, reason: reason ?? '' }),
      }),
    /** Every schedule across all chores (admin). */
    listAllSchedules: () => fetchWithAuth<ChoreSchedule[]>('/schedules'),
    /** Per person: the most they can earn on `date` and across its week. */
    possiblePoints: (date: string) =>
      fetchWithAuth<PossiblePoints[]>(`/chores/possible-points?date=${date}`),
    listSchedules: (choreId: number) =>
      fetchWithAuth<ChoreSchedule[]>(`/chores/${choreId}/schedules`),
    createSchedule: (choreId: number, data: Partial<ChoreSchedule>) =>
      fetchWithAuth<ChoreSchedule>(`/chores/${choreId}/schedules`, {
        method: 'POST',
        body: JSON.stringify(data),
      }),
    deleteSchedule: (choreId: number, scheduleId: number) =>
      fetchWithAuth(`/chores/${choreId}/schedules/${scheduleId}`, { method: 'DELETE' }),
    regenerateTTS: (choreId: number) =>
      fetchWithAuth<{ tts_audio_url: string }>(`/chores/${choreId}/tts/regenerate`, { method: 'POST' }),
  },
  points: {
    getForUser: (userId: number) => fetchWithAuth<PointsData>(`/users/${userId}/points`),
    getAllBalances: () => fetchWithAuth<PointBalance[]>('/points/balances'),
    adjust: (userId: number, amount: number, note: string) =>
      fetchWithAuth('/points/adjust', {
        method: 'POST',
        body: JSON.stringify({ user_id: userId, amount, note }),
      }),
    // Undoes one history entry (unchecks a chore, refunds a reward, or
    // cancels a penalty, adjustment or goal saving); it then drops out of
    // the history. Refused (409) if it was already undone.
    undo: (transactionId: number) =>
      fetchWithAuth<void>(`/points/transactions/${transactionId}/undo`, { method: 'POST' }),
  },
  // Parent-defined good and bad behaviours, applied in one tap (admin only).
  behaviours: {
    list: () => fetchWithAuth<Behaviour[]>('/behaviours'),
    create: (data: { name: string; points: number; sort_order?: number; parent_only?: boolean }) =>
      fetchWithAuth<Behaviour>('/behaviours', { method: 'POST', body: JSON.stringify(data) }),
    update: (id: number, data: { name: string; points: number; sort_order?: number; parent_only?: boolean }) =>
      fetchWithAuth<Behaviour>(`/behaviours/${id}`, { method: 'PUT', body: JSON.stringify(data) }),
    delete: (id: number) => fetchWithAuth<void>(`/behaviours/${id}`, { method: 'DELETE' }),
    /** Returns the ledger row, so the tap can be undone (api.points.undo). */
    apply: (id: number, userId: number, note?: string) =>
      fetchWithAuth<PointTransaction>(`/behaviours/${id}/apply`, {
        method: 'POST', body: JSON.stringify({ user_id: userId, note: note || undefined }),
      }),
    // A signed-in person with behaviours switched on: the list and their requests.
    mine: () => fetchWithAuth<Behaviour[]>('/me/behaviours'),
    today: () => fetchWithAuth<BehaviourToday>('/me/behaviours/today'),
    myRequests: () => fetchWithAuth<BehaviourRequest[]>('/me/behaviour-requests'),
    ask: (behaviourId: number, points: number) =>
      fetchWithAuth<BehaviourRequest>('/me/behaviour-requests', { method: 'POST', body: JSON.stringify({ behaviour_id: behaviourId, points }) }),
    cancelRequest: (id: number) => fetchWithAuth<void>(`/me/behaviour-requests/${id}`, { method: 'DELETE' }),
    // Parents.
    pendingRequests: () => fetchWithAuth<BehaviourRequest[]>('/behaviour-requests/pending'),
    decide: (id: number, decision: 'approve' | 'decline', note?: string) =>
      fetchWithAuth<BehaviourRequest>(`/behaviour-requests/${id}/${decision}`, {
        method: 'POST', body: JSON.stringify({ note: note || undefined }),
      }),
  },
  displaySettings: () => fetchWithAuth<DisplaySettings>('/display-settings'),
  rewards: {
    list: () => fetchWithAuth<Reward[]>('/rewards'),
    listAll: () => fetchWithAuth<Reward[]>('/rewards/all'),
    create: (data: Partial<Reward>) => fetchWithAuth<Reward>('/rewards', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
    update: (id: number, data: Partial<Reward>) => fetchWithAuth<Reward>(`/rewards/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    }),
    delete: (id: number) => fetchWithAuth(`/rewards/${id}`, { method: 'DELETE' }),
    setAssignments: (id: number, assignments: { user_id: number; custom_cost?: number }[]) =>
      fetchWithAuth(`/rewards/${id}/assignments`, {
        method: 'PUT',
        body: JSON.stringify({ assignments }),
      }),
    redeem: (id: number, pet?: PetPick) => fetchWithAuth<RewardRedemption>(`/rewards/${id}/redeem`, {
      method: 'POST',
      ...(pet ? { body: JSON.stringify({ pet }) } : {}),
    }),
    /** For a kid's card on the profile screen; no sign-in needed. */
    forProfile: (userId: number) => fetchPublic<ProfileReward[]>(`/users/${userId}/rewards`),
    /** Gets one from there without signing in (asks for the kid's PIN if set). */
    redeemFromProfile: (userId: number, rewardId: number) =>
      withPin((headers) => fetchPublic<RewardRedemption>(`/users/${userId}/rewards/${rewardId}/redeem`, { method: 'POST', headers })),
    listRedemptions: (userId: number) => fetchWithAuth<RedemptionHistory[]>(`/users/${userId}/redemptions`),
    undoRedemption: (redemptionId: number) => fetchWithAuth(`/redemptions/${redemptionId}`, { method: 'DELETE' }),
  },
  leaderboard: {
    get: (week: 'this' | 'last' = 'this') => fetchWithAuth<Leaderboard>(`/leaderboard?week=${week}`),
  },
  friends: {
    farms: () => fetchWithAuth<{ farms: FriendFarm[] }>('/friends/farms'),
    visitors: () => fetchWithAuth<{ visitors: Pet[]; gifts: FriendGift[]; goal_celebrations?: GoalCelebration[] }>('/friends/visitors'),
    settings: () => fetchWithAuth<FriendsSettings>('/admin/friends'),
    update: (data: { leaderboard_enabled?: boolean; family_name?: string; hub_url?: string; hub_key?: string }) =>
      fetchWithAuth<FriendsSettings>('/admin/friends', { method: 'PUT', body: JSON.stringify(data) }),
    updateLink: (id: number, data: { share_user_ids?: number[]; accept_member_ids?: string[]; show_pictures?: boolean; allow_visits?: boolean; goal_target?: number }) =>
      fetchWithAuth<FriendLink>(`/admin/friends/${id}`, { method: 'PUT', body: JSON.stringify(data) }),
    invite: () => fetchWithAuth<FriendLink>('/admin/friends/invites', { method: 'POST' }),
    join: (invite: string) => fetchWithAuth<FriendLink>('/admin/friends/join', { method: 'POST', body: JSON.stringify({ invite }) }),
    confirm: (id: number) => fetchWithAuth<FriendLink>(`/admin/friends/${id}/confirm`, { method: 'POST' }),
    sync: (id: number) => fetchWithAuth<FriendLink>(`/admin/friends/${id}/sync`, { method: 'POST' }),
    unlink: (id: number) => fetchWithAuth(`/admin/friends/${id}`, { method: 'DELETE' }),
  },
  pets: {
    // Servers before the empty-farm fix sent `pets: null` for a farm with no animals.
    farm: () => fetchWithAuth<Farm>('/pets').then(f => ({ ...f, pets: f.pets ?? [], graves: f.graves ?? [] })),
    mine: () => fetchWithAuth<{ enabled: boolean; pet: Pet | null }>('/me/pet'),
    adopt: (name: string, species: PetSpecies, color?: string) => fetchWithAuth<Pet>('/me/pet', {
      method: 'POST',
      body: JSON.stringify({ name, species, color }),
    }),
    update: (data: { name?: string; accessory?: PetItem | ''; sprite?: '' }) => fetchWithAuth<Pet>('/me/pet', {
      method: 'PATCH',
      body: JSON.stringify(data),
    }),
    setEnabled: (enabled: boolean) => fetchWithAuth<{ enabled: boolean; rewards_added: number; death_days: number }>('/admin/pets', {
      method: 'PUT',
      body: JSON.stringify({ enabled }),
    }),
    /** Pet deaths: 0 = animals never die, or 2-60 nights in a row sick after missed chores. */
    setDeathDays: (deathDays: number) => fetchWithAuth<{ enabled: boolean; rewards_added: number; death_days: number }>('/admin/pets', {
      method: 'PUT',
      body: JSON.stringify({ death_days: deathDays }),
    }),
    /** Ruleset and/or New tunables (fields left out keep their values; the server validates). */
    setRules: (body: { ruleset?: 'classic' | 'new'; new_rules?: Partial<PetNewRules> }) =>
      fetchWithAuth<{ enabled: boolean; rewards_added: number; death_days: number; ruleset: 'classic' | 'new'; new_rules: PetNewRules }>('/admin/pets', {
        method: 'PUT',
        body: JSON.stringify(body),
      }),
    /** New rules: pick the free gift waiting since joy reached 100. */
    joyPick: (pick: PetJoyPick) => fetchWithAuth<{ pet: Pet; item: PetFreeItem }>('/me/pet/joy-pick', {
      method: 'POST',
      body: JSON.stringify(pick),
    }),
    /** New rules: the kid has seen "Treats unlocked!" (takes the notice down). */
    treatsSeen: () => fetchWithAuth('/me/pet/treats-seen', { method: 'POST' }),
    removeGrave: (id: number) => fetchWithAuth(`/admin/pets/graves/${id}`, { method: 'DELETE' }),
    remove: (userId: number) => fetchWithAuth(`/admin/users/${userId}/pet`, { method: 'DELETE' }),
    /** Back to a new pet's health, food and joy; out of sickness and hiding. */
    reset: (userId: number) => fetchWithAuth(`/admin/users/${userId}/pet/reset`, { method: 'POST' }),
    removePicture: (userId: number) => fetchWithAuth(`/admin/users/${userId}/pet/picture`, { method: 'DELETE' }),
    // sprite: the id of the picture the parent is looking at, so one swapped since isn't approved unseen.
    approvePicture: (userId: number, approved: boolean, sprite?: string) => fetchWithAuth(`/admin/users/${userId}/pet/picture`, {
      method: 'PUT',
      body: JSON.stringify({ approved, sprite }),
    }),
  },
  commitments: {
    listForUser: (userId: number) => fetchWithAuth<RewardCommitment[]>(`/users/${userId}/commitments`),
    commit: (rewardId: number, autoContributePercent: number) =>
      fetchWithAuth<RewardCommitment>(`/rewards/${rewardId}/commit`, {
        method: 'POST',
        body: JSON.stringify({ auto_contribute_percent: autoContributePercent }),
      }),
    contribute: (commitmentId: number, amount: number) =>
      fetchWithAuth<RewardCommitment>(`/commitments/${commitmentId}/contribute`, {
        method: 'POST',
        body: JSON.stringify({ amount }),
      }),
    setAutoContribute: (commitmentId: number, percent: number) =>
      fetchWithAuth<RewardCommitment>(`/commitments/${commitmentId}/auto-contribute`, {
        method: 'PUT',
        body: JSON.stringify({ percent }),
      }),
    break: (commitmentId: number) =>
      fetchWithAuth(`/commitments/${commitmentId}`, { method: 'DELETE' }),
    getPool: (poolId: number) => fetchWithAuth<SharedCommitmentPool>(`/pools/${poolId}`),
  },
  streaks: {
    getForUser: (userId: number) => fetchWithAuth<UserStreakData>(`/users/${userId}/streak`),
    listRewards: () => fetchWithAuth<StreakRewardItem[]>('/admin/streak-rewards'),
    createReward: (data: Partial<StreakRewardItem>) =>
      fetchWithAuth<StreakRewardItem>('/admin/streak-rewards', {
        method: 'POST',
        body: JSON.stringify(data),
      }),
    deleteReward: (id: number) => fetchWithAuth(`/admin/streak-rewards/${id}`, { method: 'DELETE' }),
  },
  decay: {
    getConfig: (userId: number) => fetchWithAuth<UserDecayConfig>(`/admin/users/${userId}/decay`),
    setConfig: (userId: number, data: Partial<UserDecayConfig>) =>
      fetchWithAuth<UserDecayConfig>(`/admin/users/${userId}/decay`, {
        method: 'PUT',
        body: JSON.stringify(data),
      }),
  },
  reports: {
    get: (period: string, date: string) =>
      fetchWithAuth<any>(`/admin/reports?period=${period}&date=${date}`),
  },
  wallAI: {
    // The wall page and kid screens: no sign-in needed to read or ask for another.
    get: () => fetchPublic<WallAI>('/wall-ai'),
    newOne: () => fetchPublic<WallAI>('/wall-ai/new', { method: 'POST' }),
    // A parent's own request has no daily limit.
    newOneParent: () => fetchWithAuth<WallAI>('/admin/wall-ai/new', { method: 'POST' }),
    coach: () => fetchWithAuth<{ note: string }>('/me/coach'),
    status: () => fetchWithAuth<WallAIStatus>('/admin/wall-ai'),
    write: () => fetchWithAuth<WallAIRun>('/admin/wall-ai/write', { method: 'POST' }),
    openToday: (open: boolean) => fetchWithAuth<WallAI>('/admin/wall-ai/open-today', { method: 'PUT', body: JSON.stringify({ open }) }),
    // Rewrites today's wall note only; parents, limited per day.
    regenerateSummary: () => fetchPublic<WallRegenerateResult>('/wall-ai/summary/regenerate', { method: 'POST' }),
  },
  // Daily behaviour targets and what the wall shows (parents).
  behaviourGoals: {
    list: () => fetchWithAuth<BehaviourGoal[]>('/admin/behaviour-goals'),
    set: (userId: number, change: Partial<Omit<BehaviourGoal, 'user_id'>>) =>
      fetchWithAuth<BehaviourGoal>(`/users/${userId}/behaviour-goal`, { method: 'PUT', body: JSON.stringify(change) }),
    /** Was today's bonus paid, and is the person now under target? */
    bonusStatus: (userId: number) => fetchWithAuth<BonusStatus>(`/users/${userId}/bonus-status`),
  },
  holidays: {
    /** Running and still to come (parents). */
    list: () => fetchWithAuth<Holiday[]>('/holidays'),
    create: (data: HolidayInput) => fetchWithAuth<Holiday>('/holidays', { method: 'POST', body: JSON.stringify(data) }),
    /** One that has begun can come back with a new id: finished days keep the old one. */
    update: (id: number, data: HolidayInput) => fetchWithAuth<Holiday>(`/holidays/${id}`, { method: 'PUT', body: JSON.stringify(data) }),
    end: (id: number) => fetchWithAuth(`/holidays/${id}`, { method: 'DELETE' }),
  },
  wallPrefs: {
    mine: () => fetchWithAuth<WallPrefs>('/me/wall-prefs'),
    // Parents.
    list: () => fetchWithAuth<WallPrefs[]>('/admin/wall-prefs'),
    set: (userId: number, change: Partial<Pick<WallPrefs, 'show_on_wall' | 'show_extras'>>) =>
      fetchWithAuth<WallPrefs>(`/users/${userId}/wall-prefs`, { method: 'PUT', body: JSON.stringify(change) }),
  },
  calendar: {
    mine: () => fetchWithAuth<CalendarView>('/me/calendar'),
    // Parents.
    feeds: () => fetchWithAuth<CalendarFeed[]>('/admin/calendars'),
    create: (data: CalendarFeedInput) => fetchWithAuth<CalendarFeed>('/admin/calendars', { method: 'POST', body: JSON.stringify(data) }),
    update: (id: number, data: CalendarFeedInput) =>
      fetchWithAuth<CalendarFeed>(`/admin/calendars/${id}`, { method: 'PUT', body: JSON.stringify(data) }),
    delete: (id: number) => fetchWithAuth<void>(`/admin/calendars/${id}`, { method: 'DELETE' }),
    refresh: () => fetchWithAuth<CalendarFeed[]>('/admin/calendars/refresh', { method: 'POST' }),
    viewers: () => fetchWithAuth<{ user_id: number; visible: boolean }[]>('/admin/calendar-viewers'),
    setViewer: (userId: number, visible: boolean) =>
      fetchWithAuth(`/users/${userId}/calendar`, { method: 'PUT', body: JSON.stringify({ visible }) }),
  },
  admin: {
    getSetting: (key: string) => fetchWithAuth<{ key: string; value: string }>(`/admin/settings/${key}`),
    setSetting: (key: string, value: string) => fetchWithAuth<{ key: string; value: string }>(`/admin/settings/${key}`, {
      method: 'PUT',
      body: JSON.stringify({ value }),
    }),
    aiStatus: () => fetchWithAuth<AIStatus>('/admin/ai/status'),
    aiConfig: () => fetchWithAuth<AIConfig>('/admin/ai/config'),
    updateAIConfig: (data: { ai?: AIConnectionUpdate; tts?: AIConnectionUpdate }) =>
      fetchWithAuth<AIConfig>('/admin/ai/config', { method: 'PUT', body: JSON.stringify(data) }),
    authConfig: () => fetchWithAuth<AdminAuthConfig>('/admin/auth/config'),
    updateSessionLengths: (data: { kiosk_session_hours: number | null; personal_session_hours: number | null }) =>
      fetchWithAuth<AdminAuthConfig>('/admin/auth/sessions', { method: 'PUT', body: JSON.stringify(data) }),
    updateSignInOptions: (data: { pin_sign_in?: boolean; start_page?: string }) =>
      fetchWithAuth<AdminAuthConfig>('/admin/auth/options', { method: 'PUT', body: JSON.stringify(data) }),
    createAuthProvider: (data: AuthProviderInput) =>
      fetchWithAuth<AdminAuthConfig>('/admin/auth/providers', { method: 'POST', body: JSON.stringify(data) }),
    updateAuthProvider: (id: string, data: AuthProviderInput) =>
      fetchWithAuth<AdminAuthConfig>(`/admin/auth/providers/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(data) }),
    deleteAuthProvider: (id: string) =>
      fetchWithAuth<AdminAuthConfig>(`/admin/auth/providers/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    testAuthProvider: (id: string) =>
      fetchWithAuth<{ status: string }>(`/admin/auth/providers/${encodeURIComponent(id)}/test`, { method: 'POST' }),
    testAIReview: (choreTitle: string, photoUrl: string) =>
      fetchWithAuth<AIReviewResult>('/admin/ai/test', {
        method: 'POST',
        body: JSON.stringify({ chore_title: choreTitle, photo_url: photoUrl }),
      }),
    generateDescription: (title: string, category: string) =>
      fetchWithAuth<{ description: string }>('/admin/ai/generate-description', {
        method: 'POST',
        body: JSON.stringify({ title, category }),
      }),
    regenerateAllTTS: () =>
      fetchWithAuth<{ status: string }>('/admin/tts/regenerate', { method: 'POST' }),
    getAISummary: (userId: number, period: string, date: string) =>
      fetchWithAuth<{ summary: string }>(`/admin/reports/ai-summary?user_id=${userId}&period=${period}&date=${date}`),
    exportConfig: async (sections: string[]) => {
      const resp = await fetch(`${API_BASE}/admin/export-config?sections=${sections.join(',')}`, { credentials: 'same-origin' });
      if (!resp.ok) throw new Error('export failed');
      return resp.blob();
    },
  },
  setup: (data: { parent: { name: string; pin: string; color?: string }; children: { name: string; theme: string; color?: string }[]; chores: { title: string; icon: string; category: string; points_value: number }[] }) =>
    fetchPublic<{ admin: User; children: User[] }>('/setup', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
  triggers: {
    listForChore: (choreId: number) =>
      fetchWithAuth<ChoreTrigger[]>(`/chores/${choreId}/triggers`),
    create: (choreId: number, data: Partial<ChoreTrigger>) =>
      fetchWithAuth<ChoreTrigger>(`/chores/${choreId}/triggers`, {
        method: 'POST',
        body: JSON.stringify(data),
      }),
    update: (triggerId: number, data: Partial<ChoreTrigger>) =>
      fetchWithAuth<ChoreTrigger>(`/triggers/${triggerId}`, {
        method: 'PUT',
        body: JSON.stringify(data),
      }),
    delete: (triggerId: number) =>
      fetchWithAuth(`/triggers/${triggerId}`, { method: 'DELETE' }),
  },
  tokens: {
    list: () => fetchWithAuth<APIToken[]>('/admin/tokens'),
    create: (name: string) => fetchWithAuth<{ id: number; name: string; token: string }>('/admin/tokens', {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),
    revoke: (id: number) => fetchWithAuth('/admin/tokens/' + id, { method: 'DELETE' }),
  },
  webhooks: {
    list: () => fetchWithAuth<Webhook[]>('/admin/webhooks'),
    create: (data: { url: string; secret?: string; events?: string }) =>
      fetchWithAuth<Webhook>('/admin/webhooks', {
        method: 'POST',
        body: JSON.stringify(data),
      }),
    update: (id: number, data: Partial<Webhook>) =>
      fetchWithAuth<Webhook>(`/admin/webhooks/${id}`, {
        method: 'PUT',
        body: JSON.stringify(data),
      }),
    delete: (id: number) => fetchWithAuth(`/admin/webhooks/${id}`, { method: 'DELETE' }),
    listDeliveries: (id: number) => fetchWithAuth<WebhookDelivery[]>(`/admin/webhooks/${id}/deliveries`),
  },
};

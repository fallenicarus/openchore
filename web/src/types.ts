// A person's skin (users.theme). An empty theme resolves by age on the client.
export type Theme = 'sunroom' | 'blocks' | 'tint';

// A person's colour key (users.color). Each theme defines its own shade.
export type PersonColor = 'coral' | 'mint' | 'butter' | 'sky' | 'rose' | 'leaf' | 'lilac' | 'sand';

export const PERSON_COLORS: readonly PersonColor[] = ['coral', 'mint', 'butter', 'sky', 'rose', 'leaf', 'lilac', 'sand'];

export interface SoundDef {
  notes: { freq: number; duration: number; delay: number }[];
  waveform: OscillatorType;
  gain: number;
}

// What a skin may change about feedback. Words, categories and greetings are
// shared by every skin (design i18n); only sounds and the buzz differ.
export interface ThemeConfig {
  sounds: {
    complete: SoundDef;
    allDone: SoundDef;
  };
  /** navigator.vibrate pattern on finishing a chore. */
  vibrate: number | number[];
}

export const THEME_CONFIG: Record<Theme, ThemeConfig> = {
  sunroom: {
    sounds: {
      complete: {
        notes: [
          { freq: 523, duration: 0.12, delay: 0 },
          { freq: 659, duration: 0.18, delay: 0.1 },
        ],
        waveform: 'sine',
        gain: 0.15,
      },
      allDone: {
        notes: [
          { freq: 523, duration: 0.12, delay: 0 },
          { freq: 659, duration: 0.12, delay: 0.1 },
          { freq: 784, duration: 0.12, delay: 0.2 },
          { freq: 1047, duration: 0.3, delay: 0.3 },
        ],
        waveform: 'sine',
        gain: 0.15,
      },
    },
    vibrate: 50,
  },
  blocks: {
    sounds: {
      complete: {
        notes: [
          { freq: 262, duration: 0.1, delay: 0 },
          { freq: 330, duration: 0.1, delay: 0.08 },
          { freq: 392, duration: 0.2, delay: 0.16 },
        ],
        waveform: 'triangle',
        gain: 0.12,
      },
      allDone: {
        notes: [
          { freq: 262, duration: 0.1, delay: 0 },
          { freq: 330, duration: 0.1, delay: 0.08 },
          { freq: 392, duration: 0.1, delay: 0.16 },
          { freq: 523, duration: 0.15, delay: 0.24 },
          { freq: 659, duration: 0.15, delay: 0.35 },
          { freq: 784, duration: 0.35, delay: 0.46 },
        ],
        waveform: 'triangle',
        gain: 0.12,
      },
    },
    vibrate: [30, 40, 30],
  },
  tint: {
    sounds: {
      complete: {
        notes: [
          { freq: 880, duration: 0.08, delay: 0 },
          { freq: 1100, duration: 0.06, delay: 0.06 },
          { freq: 1320, duration: 0.12, delay: 0.1 },
        ],
        waveform: 'sine',
        gain: 0.1,
      },
      allDone: {
        notes: [
          { freq: 440, duration: 0.08, delay: 0 },
          { freq: 554, duration: 0.08, delay: 0.06 },
          { freq: 659, duration: 0.08, delay: 0.12 },
          { freq: 880, duration: 0.1, delay: 0.18 },
          { freq: 1100, duration: 0.1, delay: 0.26 },
          { freq: 1320, duration: 0.25, delay: 0.34 },
        ],
        waveform: 'sine',
        gain: 0.1,
      },
    },
    vibrate: 40,
  },
};

/** list: the usual grouped list; grid: big cards for tablets; big: few huge buttons for little kids. */
export type TodayLayout = 'list' | 'grid' | 'big';

/** One background picture for the wall display. */
export interface CalendarEvent {
  title: string;
  all_day: boolean;
  /** Timed events only. */
  start?: string;
  end?: string;
  start_date: string;
  /** The last day it covers. */
  end_date: string;
  color: string;
  user_id: number | null;
}

export interface CalendarView {
  visible: boolean;
  today: string;
  configured: boolean;
  stale: boolean;
  events: CalendarEvent[];
}

export interface CalendarFeed {
  id: number;
  label: string;
  color: string;
  user_id: number | null;
  enabled: boolean;
  last_ok_at: string | null;
  last_error: string;
}

export interface CalendarFeedInput {
  label?: string;
  color?: string;
  /** 0: the whole family's. */
  user_id?: number;
  /** Write-only: never sent back. */
  url?: string;
  enabled?: boolean;
}

export interface Wallpaper {
  id: string;
  url: string;
  title: string;
  credit: string;
}

/** How the wall display draws itself (GET /wallpapers, public). */
export interface WallSettings {
  style: 'classic' | 'wallpaper';
  source: 'bundled' | 'bing';
  wallpapers: Wallpaper[];
  /** People switched off the wall's chore list. */
  hidden_people: number[];
  /** Evening dim and overnight black, on the wall device's own clock. */
  sleep?: WallSleep;
  /** One number per person a parent chose to show; never behaviour names. */
  behaviour_badges?: BehaviourBadge[];
}

export interface BehaviourBadge {
  user_id: number;
  mode: 'net' | 'positive';
  value: number;
}

/** A person's daily behaviour target (Manage → Settings → Behaviour points). */
export interface BehaviourGoal {
  user_id: number;
  /** 0 is off. */
  target: number;
  bonus: number;
  include_chores: boolean;
  wall_mode: 'net' | 'positive' | 'hidden';
}

export interface BehaviourLogEntry {
  name: string;
  count: number;
  points: number;
}

/** A person's behaviour day so far, in the family's time zone. */
export interface BehaviourToday {
  date: string;
  positive: number;
  negative: number;
  net: number;
  log: BehaviourLogEntry[];
  target: number;
  bonus: number;
  /** What the target is measured on (behaviours, plus chores if switched on). */
  counted: number;
  include_chores: boolean;
  bonus_paid: boolean;
}

export interface BonusStatus {
  date: string;
  target: number;
  counted: number;
  bonus_amount: number;
  bonus_transaction_id?: number;
  paid: boolean;
  below_target: boolean;
}

/** Wall sleep schedule: times are "HH:MM". Weekend = Friday and Saturday nights. */
export interface WallSleep {
  enabled: boolean;
  start: string;
  wake: string;
  weekend_start: string;
  weekend_wake: string;
  dim: boolean;
  dim_start: string;
}

/** One person's wall choices (Manage → Settings → Wall people). */
export interface WallPrefs {
  user_id: number;
  show_on_wall: boolean;
  show_extras: boolean;
}

/** Family-wide choices the person screens follow (GET /display-settings). */
export interface DisplaySettings {
  /** parent: each person's layout is set by a parent; toggle: a list/grid switch on Today. */
  today_layout_mode: 'parent' | 'toggle';
  /** Show the behaviours panel on a signed-in parent's Today screen. */
  behaviours_on_today: boolean;
}

/** A parent-defined behaviour worth a fixed number of points (negative for misbehaviour). */
export interface BehaviourRequest {
  id: number;
  user_id: number;
  behaviour_id?: number;
  /** The behaviour's name and points when it was asked for; approving applies these. */
  name: string;
  points: number;
  status: 'pending' | 'approved' | 'declined';
  parent_note: string;
  created_at: string;
  decided_at?: string;
  /** What the behaviour is worth now; absent once it's deleted. */
  current_points?: number;
  /** Approved, then the points were undone from the history. */
  undone: boolean;
}

export interface Behaviour {
  id: number;
  name: string;
  points: number;
  sort_order: number;
  /** Only a parent can give it; kids see it but can't ask. */
  parent_only: boolean;
  created_at: string;
}

export const PIN_ACTIONS = ['rewards', 'care', 'goals', 'animal', 'open'] as const;
export type PinAction = typeof PIN_ACTIONS[number];

/** A reward on a kid's card on the profile screen (public). */
export interface ProfileReward {
  id: number;
  name: string;
  icon?: string;
  cost: number;
  /** Already paid for from a savings goal: spendable points stay as they are. */
  saved: boolean;
}

export interface User {
  id: number;
  name: string;
  avatar_url: string;
  /** A picture a parent set for them; avatar_url is the one on show. */
  photo_url?: string;
  role: 'admin' | 'child';
  age?: number;
  theme: Theme;
  line_color?: string;
  color?: PersonColor;
  paused: boolean;
  /** How their Today screen lays out chores; set by a parent. */
  today_layout?: TodayLayout;
  /** Sees the behaviour list on their own screens and can ask for one. */
  behaviours_visible?: boolean;
  has_pin: boolean;
  // Digits in the PIN, so the PIN pad submits on the last one. Absent when
  // there's no PIN or it was set before lengths were recorded.
  pin_length?: number;
  /** What a kid's PIN is asked for; a parent's always locks their profile. */
  pin_for?: PinAction[];
  /** The PIN is tapped as pictures (each a digit 1-9). */
  pin_pictures?: boolean;
  // IDs of OIDC providers linked to this profile ("Continue with ...").
  auth_providers: string[];
  created_at: string;
}

export interface SessionInfo {
  method: 'tap' | 'pin' | 'oidc' | 'upload';
  expires_at: string;
  // Personal-device (OIDC) sessions persist and skip the kiosk idle logout.
  persistent: boolean;
  provider?: string;
}

export interface AuthSession {
  user: User;
  session: SessionInfo;
}

export interface AuthProvider {
  id: string;
  name: string;
}

/** Shapes the sign-in screen; readable before anyone signs in. */
export interface SignInOptions {
  /** False: people with a linked account must use it instead of a PIN. */
  pin_sign_in: boolean;
  /** Where a signed-out visitor to / lands. /login and /ambient always work. */
  start_page: 'picker' | 'wall' | 'provider';
  start_provider?: string;
}

export interface LinkedIdentity {
  id: number;
  user_id: number;
  provider: string;
  email?: string;
  display_name?: string;
  created_at: string;
  last_login_at?: string;
}

/** A chore's category. Optional chores never count toward the day. */
export type ChoreCategory = 'required' | 'core' | 'bonus' | 'optional';

export interface Chore {
  id: number;
  title: string;
  description: string;
  category: ChoreCategory;
  icon?: string;
  points_value: number;
  missed_penalty_value: number;
  estimated_minutes?: number;
  requires_approval: boolean;
  requires_photo: boolean;
  photo_source?: 'child' | 'external' | 'both';
  /** Another app finishes it through the API; the assignee can't tick it. */
  auto_complete?: boolean;
  tts_audio_url?: string;
  /** "manual", "self" (a person added it for themselves), … */
  source?: string;
  created_by?: number;
}

/** A task a person added to their own list (always Optional, 0 points). */
export interface OwnChore extends Chore {
  schedules: ChoreSchedule[];
  /** False once a grown-up has changed it (points or category). */
  editable: boolean;
}

/** When an own task shows up: exactly one of the three. */
export interface OwnChoreWhen {
  specific_date?: string;
  days_of_week?: number[];
  recurrence_interval?: number;
  start_date?: string;
  end_date?: string;
}

export interface OwnChoreInput {
  title?: string;
  description?: string;
  icon?: string;
  when?: OwnChoreWhen;
}

export interface ChoreSchedule {
  id: number;
  chore_id: number;
  assigned_to: number;
  assignment_type: string;
  day_of_week?: number;
  specific_date?: string;
  available_at?: string;
  due_by?: string;
  expiry_penalty: 'block' | 'no_points' | 'penalty';
  expiry_penalty_value: number;
  points_multiplier: number;
  start_date?: string;
  end_date?: string;
  recurrence_interval?: number;
  recurrence_start?: string;
  created_at: string;
}

/** The most a person can earn on a day and across its Mon–Sun week. */
export interface PossiblePoints {
  user_id: number;
  today: number;
  week: number;
}

export const DAY_NAMES = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'] as const;

// --- Points & Rewards ---

export interface PointTransaction {
  id: number;
  user_id: number;
  amount: number;
  reason: 'chore_complete' | 'chore_uncomplete' | 'reward_redeem' | 'streak_bonus' | 'admin_adjust' | 'expiry_penalty' | 'points_decay' | 'missed_chore' | 'commit_to_goal' | 'goal_break' | 'behaviour';
  reference_id?: number;
  note?: string;
  idempotency_key?: string;
  created_at: string;
}

export interface RewardCommitment {
  id: number;
  user_id: number;
  reward_id: number;
  reward_name?: string;
  reward_icon?: string;
  target_cost: number;
  amount_saved: number;
  auto_contribute_percent: number;
  status: 'active' | 'redeemed' | 'cancelled';
  shared_pool_id?: number;
  pool?: SharedCommitmentPool;
  created_at: string;
  redeemed_at?: string;
  cancelled_at?: string;
}

export interface PointsData {
  balance: number;
  committed: number;
  active_commitments: RewardCommitment[];
  transactions: PointTransaction[];
}

export interface PointBalance {
  user_id: number;
  balance: number;
}

export interface RewardAssignment {
  id: number;
  reward_id: number;
  user_id: number;
  custom_cost?: number;
}

export interface Reward {
  id: number;
  name: string;
  description: string;
  icon?: string;
  cost: number;
  effective_cost: number;
  /** null or absent: unlimited. */
  stock?: number | null;
  active: boolean;
  shareable: boolean;
  /** '' for an ordinary reward; otherwise it cares for the person's farm animal. */
  pet_action?: PetAction | '';
  /** The accessory an "accessory" reward gives, or the character a "character" reward gives. */
  pet_item?: PetItem;
  created_by: number;
  created_at: string;
  assignments?: RewardAssignment[];
}

// --- Farm pets ---

export type PetAction = 'feed' | 'treat' | 'play' | 'accessory' | 'new_animal' | 'restyle' | 'design' | 'picture' | 'character' | 'gift' | 'playdate';
/** What a person picks when redeeming new_animal / restyle / design rewards. */
export interface PetPick {
  species?: PetSpecies; color?: string; slot?: PetItemSlot; image?: string;
  /** gift: the friend whose animal gets it (a leaderboard key). */
  friend?: string;
  /** playdate: the linked family to visit. */
  link?: number;
}
export type PetSpecies = 'horse' | 'dog' | 'cat' | 'chicken' | 'cow' | 'pig' | 'sheep' | 'goat';
/** A built-in accessory key, or a custom emoji accessory `e:<head|face|neck>:<emoji>`. */
export type PetItem = string;
export type PetItemSlot = 'head' | 'face' | 'neck';
export type PetMood = 'hiding' | 'very_sick' | 'sick' | 'hungry' | 'bored' | 'happy' | 'content';

export const PET_SPECIES: PetSpecies[] = ['horse', 'dog', 'cat', 'chicken', 'cow', 'pig', 'sheep', 'goat'];
export const PET_ITEMS: PetItem[] = [
  'straw_hat', 'cowboy_hat', 'flower_crown', 'crown', 'party_hat', 'top_hat', 'beanie', 'wizard_hat', 'pirate_hat', 'flower', 'bow',
  'sunglasses', 'round_glasses', 'heart_glasses',
  'bandana', 'scarf', 'bell', 'bowtie', 'medal',
];
export const PET_ITEM_SLOTS: PetItemSlot[] = ['head', 'face', 'neck'];
/** Ready-made characters a "character" reward turns the animal into (model.PetCharacters). */
export const PET_CHARACTERS = ['dragon', 'gnome', 'hippogriff', 'unicorn', 'yeti', 'phoenix', 'griffin'] as const;
export type PetCharacter = (typeof PET_CHARACTERS)[number];
/** Where the server serves a character's six-frame picture strip. */
export const characterPictureUrl = (id: string) => `/api/pets/characters/${id}.png`;
/** Each species' coat colours; the first is the default. */
export const PET_COLORS: Record<PetSpecies, string[]> = {
  horse: ['chestnut', 'black', 'grey', 'palomino'],
  dog: ['golden', 'chocolate', 'black', 'white'],
  cat: ['ginger', 'grey', 'black', 'white'],
  chicken: ['white', 'brown', 'black', 'golden'],
  cow: ['holstein', 'jersey', 'black', 'red'],
  pig: ['pink', 'black', 'ginger', 'spotted'],
  sheep: ['white', 'cream', 'brown', 'black'],
  goat: ['white', 'tan', 'brown', 'black'],
};

export interface Pet {
  id: number;
  user_id: number;
  name: string;
  species: PetSpecies;
  /** Coat colour from PET_COLORS; empty = the species' default. */
  color?: string;
  health: number;
  fullness: number;
  joy: number;
  accessory?: PetItem | '';
  /** The person's own picture, shown in place of the drawn animal (docs/custom-animals.md). */
  sprite?: string;
  /** Frames in that picture, side by side: stand, walk, walk, sick, lying down, happy (1 = a single picture). */
  sprite_frames?: number;
  /** A parent has said the picture may be sent to friend families. */
  sprite_approved?: boolean;
  /** The picture is this ready-made character, from a "character" reward. */
  character?: PetCharacter;
  /** A friend family's animal: its picture as a data: URL (set instead of sprite). */
  sprite_data?: string;
  /** The owner came first on last week's leaderboard. */
  ribbon?: boolean;
  /** A friend family's animal here on a playdate; family says whose. */
  visiting?: boolean;
  family?: string;
  /** A friend family's animal: its owner's leaderboard key, e.g. to send it a gift. */
  friend_key?: string;
  items: PetItem[];
  last_missed_date?: string;
  mood: PetMood;
  /** All of today's chores are done, so health already shows tonight's gain. */
  healed_today?: boolean;
  /** Pet deaths are on and it's sick: this many more nights ending sick and it dies (1 = tonight). */
  days_left?: number;
  /** Nights in a row it ended sick after missed chores (a day with every chore done resets it). */
  sick_days?: number;
  hiding: boolean;
  sick: boolean;
  can_play: boolean;
  owner_name?: string;
  owner_color?: string;
  /** New rules: joy reached 100 and a free gift is waiting to be picked. */
  joy_pick_pending?: boolean;
  /** New rules: joy just crossed up to the treat line and the kid hasn't opened the farm since. */
  treats_unlocked?: boolean;
  /** New rules: the free gifts it has now, with when each goes away. */
  joy_items?: PetFreeItem[];
}

/** A free gift picked when joy reached 100 (New rules). */
export interface PetFreeItem {
  kind: 'accessory' | 'coat' | 'character' | 'animal' | 'picture';
  /** Accessory, coat colour, character or species; absent for a picture. */
  item?: string;
  /** When it goes away; absent = forever. */
  expires_at?: string;
}

/** The free gifts a parent can allow under the New rules (model.PetJoyChoices order). */
export const PET_JOY_CHOICES = ['hats', 'glasses', 'bandana', 'flower_crown', 'coat', 'character', 'animal', 'picture'] as const;
export type PetJoyChoice = (typeof PET_JOY_CHOICES)[number];

/** What a kid picks with POST /api/me/pet/joy-pick. */
export interface PetJoyPick {
  choice: PetJoyChoice;
  /** Accessory id (hats, glasses, ...) or character id. */
  item?: string;
  /** Coat, or the new animal's coat. */
  color?: string;
  species?: PetSpecies;
  /** Own picture, as a data: URL. */
  image?: string;
}

/** The tombstone of a farm animal that died (pet deaths, docs/pets.md). */
export interface PetGrave {
  id: number;
  user_id: number;
  name: string;
  species: PetSpecies;
  color?: string;
  adopted_on: string;
  died_on: string;
  owner_name?: string;
  owner_color?: string;
}

export interface Farm {
  enabled: boolean;
  pets: Pet[];
  /** Animals that died; absent from older servers. */
  graves?: PetGrave[];
  /** Pet deaths: animals ending this many days in a row sick die (0 = never). */
  death_days?: number;
  /** Farm pets ruleset; absent from older servers (= classic). */
  ruleset?: 'classic' | 'new';
  /** Tunables for the New ruleset (filled with defaults even under classic). */
  new_rules?: PetNewRules;
  /** The accessories each accessory choice of new_rules.free_joy_items offers. */
  joy_accessories?: Partial<Record<PetJoyChoice, string[]>>;
}

export interface PetNewRules {
  full_day_health: number;
  comeback_multiplier: number;
  comeback_below: number;
  starve_health: number;
  full_day_food: number;
  nightly_food_drop: number;
  joy_positive_day: number;
  joy_negative_day: number;
  joy_neutral_day: number;
  joy_reset_after_pick: number;
  treat_play_unlock_joy: number;
  treat_play_cost: number;
  /** Days a free joy item lasts; 0 = forever. */
  joy_item_days: number;
  free_joy_items: PetJoyChoice[];
}

export interface PoolContributor {
  user_id: number;
  user_name: string;
  avatar_url?: string;
  amount_saved: number;
}

export interface SharedCommitmentPool {
  id: number;
  reward_id: number;
  reward_name?: string;
  reward_icon?: string;
  target_cost: number;
  amount_saved: number;
  status: 'active' | 'redeemed' | 'cancelled';
  contributors?: PoolContributor[];
  created_at: string;
  redeemed_at?: string;
}

export interface RewardRedemption {
  id: number;
  reward_id: number;
  user_id: number;
  points_spent: number;
  created_at: string;
}

// --- Streaks ---

export interface UserStreakData {
  current_streak: number;
  longest_streak: number;
  streak_start_date?: string;
  earned_rewards: StreakRewardItem[];
  next_reward?: StreakRewardItem & { days_remaining: number };
}

export interface StreakRewardItem {
  id: number;
  streak_days: number;
  bonus_points: number;
  label: string;
}

export interface ScheduledChore {
  schedule_id: number;
  chore_id: number;
  title: string;
  description: string;
  category: ChoreCategory;
  icon?: string;
  points_value: number;
  missed_penalty_value: number;
  estimated_minutes?: number;
  requires_approval: boolean;
  requires_photo: boolean;
  photo_source?: 'child' | 'external' | 'both';
  /** Another app finishes it through the API; the assignee can't tick it. */
  auto_complete?: boolean;
  assignment_type: string;
  available_at?: string;
  due_by?: string;
  expiry_penalty: 'block' | 'no_points' | 'penalty';
  expiry_penalty_value: number;
  available: boolean;
  expired: boolean;
  completed: boolean;
  completion_id?: number;
  completed_at?: string;
  photo_url?: string;
  date: string;
  completion_status?: 'approved' | 'pending' | 'rejected' | 'excused';
  ai_feedback?: string;
  completed_by_name?: string;
  completed_by_sibling?: boolean;
  tts_audio_url?: string;
  /** Name of the holiday this day is in for this person. */
  holiday?: string;
  /** Missing it that day costs nothing (the holiday's "No penalties"). */
  no_penalties?: boolean;
}

/** Weekdays from start to end use a weekend day's chores (Settings → Holidays). */
export interface Holiday {
  id: number;
  name: string;
  start_date: string;
  end_date: string;
  use_day: 'saturday' | 'sunday';
  no_penalties: boolean;
  everyone: boolean;
  user_ids: number[];
  /** Weekend-only chores that don't repeat on the weekdays. */
  skip_chore_ids: number[];
}
export type HolidayInput = Omit<Holiday, 'id'>;

// Shape of rows returned by GET /api/completions/pending. Exposed as a typed
// surface (the admin UI cares about assigned_user_id to attribute pending
// approvals to the kid the chore belongs to, not just whoever clicked it).
export interface PendingCompletion {
  id: number;
  chore_id: number;
  chore_title: string;
  child_name: string;
  assigned_user_id: number;
  photo_url: string;
  completion_date: string;
  completed_at: string;
  // Who clicked "complete" (child_name is their name).
  completed_by?: number;
  category?: ChoreCategory;
  icon?: string;
  points_value?: number;
  // Whether the chore needs a photo, and who takes it. A "child" chore
  // pending without a photo was finished via "No photo? Finish anyway";
  // for "external"/"both" the photo can still be attached later.
  requires_photo?: boolean;
  photo_source?: 'child' | 'external' | 'both';
  // The AI photo reviewer's advisory note, once a review has run.
  // ai_complete is its read on the photo (absent until reviewed).
  ai_feedback?: string;
  ai_confidence?: number;
  ai_complete?: boolean;
}

export interface UserDecayConfig {
  user_id: number;
  enabled: boolean;
  decay_rate: number;
  decay_interval_hours: number;
  last_decay_at?: string;
}

export interface RedemptionHistory {
  id: number;
  reward_name: string;
  reward_icon: string;
  points_spent: number;
  created_at: string;
}

export interface ChoreTrigger {
  id: number;
  uuid: string;
  chore_id: number;
  default_assigned_to?: number;
  default_due_by?: string;
  default_available_at?: string;
  enabled: boolean;
  cooldown_minutes: number;
  assignment_type: string;
  allow_repeat?: boolean;
  last_triggered_at?: string;
  created_at: string;
}

export interface Webhook {
  id: number;
  url: string;
  secret: string;
  events: string;
  active: boolean;
  created_at: string;
}

export interface APIToken {
  id: number;
  name: string;
  last_used_at?: string;
  revoked: boolean;
  created_at: string;
}

export interface WebhookDelivery {
  id: number;
  webhook_id: number;
  event: string;
  payload: string;
  status_code?: number;
  response_body?: string;
  error?: string;
  created_at: string;
}

// Which optional AI services the server has configured.
export interface AIStatus {
  ai: { configured: boolean; model?: string };
  tts: { configured: boolean; model?: string };
}

/** Where one OpenAI-compatible service lives. The key is write-only. */
export interface AIConnection {
  base_url: string;
  model: string;
  api_key_set: boolean;
  /** Set by AI_BASE_URL / TTS_BASE_URL: read-only in the UI. */
  from_env: boolean;
}

export interface AIConfig {
  ai: AIConnection;
  tts: AIConnection;
}

/** One section of an AI config update. Omit api_key to keep the saved one; '' clears it. */
export interface AIConnectionUpdate {
  base_url: string;
  model: string;
  api_key?: string;
}

/** A single sign-on provider as the admin Sign-in settings show it. */
export interface AdminAuthProvider {
  id: string;
  name: string;
  issuer: string;
  client_id: string;
  client_secret_set: boolean;
  scopes: string;
  prompt: string;
  /** 'config' = config.yaml or OIDC_* environment variables (read-only). */
  source: 'config' | 'settings';
  linked_accounts: number;
  redirect_uri: string;
}

export interface SessionLength {
  hours: number;
  default_hours: number;
  from_config: boolean;
}

export interface AdminAuthConfig {
  providers: AdminAuthProvider[];
  callback_base: string;
  public_url_from_config: boolean;
  kiosk_session: SessionLength;
  personal_session: SessionLength;
  sign_in: AdminSignInOptions;
}

export interface AdminSignInOptions {
  pin_sign_in: boolean;
  pin_sign_in_from_config: boolean;
  /** 'picker', 'wall' or 'provider:<id>'. */
  start_page: string;
  start_page_from_config: boolean;
}

/** Body of create/update provider. Omit client_secret on update to keep it. */
export interface AuthProviderInput {
  id?: string;
  name: string;
  issuer: string;
  client_id: string;
  client_secret?: string;
  scopes: string;
  prompt: string;
}

export interface AIReviewResult {
  complete: boolean;
  confidence: number;
  feedback: string;
  would_approve: boolean;
  elapsed_ms: number;
}

// --- Leaderboard & friend families (docs/friends.md) ---

export interface LeaderboardEntry {
  key: string;
  name: string;
  color?: string;
  /** Set for people from a friend family. */
  family?: string;
  link_id?: number;
  /** Set for this household's people. */
  user_id?: number;
  streak: number;
  paused?: boolean;
  assigned: number;
  done: number;
  bonus: number;
  /** The score in hundredths, 0 to 10000: what people are ranked on. */
  share: number;
  /** The score out of 100: share of assigned chore points earned (of chores, if the chores carry no points). */
  percent: number;
  /** 0 = not ranked yet (fewer than min_assigned chores this week). */
  rank: number;
  /** Came first last week, so wears the ribbon this week. */
  winner?: boolean;
}

export interface LeaderboardFamily { link_id: number; name: string; snapshot_at?: string; pets: number }

export interface Leaderboard {
  enabled: boolean;
  week_start: string;
  week_end: string;
  min_assigned: number;
  entries: LeaderboardEntry[];
  families: LeaderboardFamily[];
  /** This household and each linked family as two teams. */
  teams: LeaderboardTeam[];
}

export interface TeamSide { people: number; score: number }
export interface TeamGoal { target: number; state: 'active' | 'ours' | 'theirs' | 'differs'; their_target?: number; met: boolean }
export interface LeaderboardTeam { link_id: number; family: string; ours: TeamSide; theirs: TeamSide; together: TeamSide; goal?: TeamGoal }

/** An agreed weekly team goal reached with a friend family, celebrated on both farms. */
export interface GoalCelebration {
  link_id: number;
  family: string;
  week: 'this' | 'last';
  week_start: string;
  target: number;
  score: number;
}

/** A treat a friend sent one of this household's animals today. */
export interface FriendGift { to_user_id: number; from: string; family: string }

export interface FriendFarm { link_id: number; family: string; snapshot_at?: string; pets: Pet[]; goal_celebration?: GoalCelebration }

export interface FriendLink {
  id: number;
  status: 'waiting' | 'pending_confirm' | 'active' | 'ended';
  side?: 'a' | 'b';
  peer_pending?: boolean;
  peer_name: string;
  hub_url: string;
  /** Show this family's custom animal pictures here. */
  show_pictures: boolean;
  /** Take gifts and playdates from this family. */
  allow_visits: boolean;
  /** The team goal for this week, if either family has put one forward. */
  goal?: TeamGoal | null;
  invite?: string;
  invite_expires?: string;
  /** This household's people: shared = sent to this family; accepted = they chose to show them. */
  outbound: { id: number; name: string; color?: string; role: string; shared: boolean; accepted: boolean }[];
  /** The people this family offers: accepted = shown here. */
  inbound: { id: string; name: string; color?: string; accepted: boolean }[];
  snapshot_at?: string;
  last_sync_at?: string;
  last_error?: string;
  created_at: string;
}

export interface FriendsSettings {
  leaderboard_enabled: boolean;
  family_name: string;
  hub_url: string;
  hub_key_set: boolean;
  hub_from_env: boolean;
  links: FriendLink[];
}

// The wall page's daily text (summary, word, joke or riddle).
export interface WallWord { word: string; part: string; meaning: string; example: string }
export interface WallFun {
  kind: 'joke' | 'riddle';
  text: string;
  answer?: string;
  /** There is an answer or punchline to tap for, even while the server holds it back. */
  has_answer: boolean;
}
export interface WallAI {
  day: string;
  summary?: string;
  word?: WallWord;
  fun?: WallFun;
  /** Every joke and riddle shown today, oldest first; the last is `fun`. Starts again at midnight. */
  fun_today?: WallFun[];
  /** Daily limit on New one from the wall and kid screens (0: only a signed-in parent) and what is left today. Parents have no limit. */
  new_per_day?: number;
  new_left?: number;
  /** Daily limit on the wall's Regenerate (0 hides it), what is left today, and whether AI is set up with the note on. */
  summary_rewrites_per_day?: number;
  summary_rewrites_left?: number;
  ai_configured?: boolean;
  /** False when the household turned automatic writing off; the wall then offers Write. */
  auto_write?: boolean;
  /** Answers may be shown now; the server leaves them out until then. */
  reveal_open: boolean;
  reveal_mode: 'anytime' | 'time' | 'parent';
  /** "HH:MM" when the rule is "after a time". */
  opens_at?: string;
}
export interface WallAIRun { summary: string; word: string; fun: string; error?: string }
export interface WallAIStatus {
  ai_configured: boolean;
  /** The server's date, and whether a parent opened answers for it. */
  day: string;
  reveal_open_today: boolean;
  summary_written_at?: string;
  summary_tokens?: number;
  /** A parent's Regenerate on the wall note: the daily limit (0 = off) and what is left today. */
  summary_rewrites_per_day: number;
  summary_rewrites_left: number;
}
export interface WallRegenerateResult { wall: WallAI; rewrites_left: number }

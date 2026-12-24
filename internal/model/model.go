package model

import (
	"database/sql/driver"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DateFormat is the standard YYYY-MM-DD date layout used throughout the application.
const DateFormat = "2006-01-02"

// Chore categories
const (
	CategoryRequired = "required"
	CategoryCore     = "core"
	CategoryBonus    = "bonus"
	// CategoryOptional chores are never expected: they don't count toward
	// finishing the day (streaks, missed-chore penalties, decay, the bonus
	// gate) and their points, if any, are paid straight away. Kids can add
	// their own, always worth 0 points.
	CategoryOptional = "optional"
)

// ValidCategory reports whether c is a known chore category.
func ValidCategory(c string) bool {
	switch c {
	case CategoryRequired, CategoryCore, CategoryBonus, CategoryOptional:
		return true
	}
	return false
}

// CountsTowardDay reports whether a chore of this category has to be done
// for the day to count as complete (streaks, penalties, decay, bonus gate).
func CountsTowardDay(c string) bool {
	return c == CategoryRequired || c == CategoryCore
}

// ChoreSourceSelf marks a chore a person added for themselves (kid
// self-service). Such chores are always optional and worth 0 points.
const ChoreSourceSelf = "self"

// Completion statuses
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"
	StatusExcused  = "excused"
)

// Point transaction reasons
const (
	ReasonChoreComplete   = "chore_complete"
	ReasonChoreUncomplete = "chore_uncomplete"
	ReasonAdminAdjust     = "admin_adjust"
	ReasonRewardRedeem    = "reward_redeem"
	ReasonExpiryPenalty   = "expiry_penalty"
	ReasonPointsDecay     = "points_decay"
	ReasonMissedChore     = "missed_chore"
	ReasonCommitToGoal    = "commit_to_goal"
	ReasonGoalBreak       = "goal_break"
	ReasonStreakBonus     = "streak_bonus"
	// ReasonBehaviour is a parent tapping a behaviour (Behaviour) for someone.
	ReasonBehaviour = "behaviour"
)

// Commitment statuses
const (
	CommitmentActive    = "active"
	CommitmentRedeemed  = "redeemed"
	CommitmentCancelled = "cancelled"
)

// Photo source modes
const (
	PhotoSourceChild    = "child"
	PhotoSourceExternal = "external"
	PhotoSourceBoth     = "both"
)

// Assignment types
const (
	AssignmentIndividual = "individual"
	AssignmentFamily     = "family"
	AssignmentFCFS       = "fcfs"
)

// Expiry penalty modes
const (
	ExpiryBlock    = "block"
	ExpiryNoPoints = "no_points"
	ExpiryPenalty  = "penalty"
)

// User is a household member. AuthProviders lists the IDs of the OIDC
// providers linked to the profile so the login screen can offer "Continue
// with ..." after the profile is tapped; subjects and emails are never
// exposed on the public listing.
type User struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
	// PhotoURL is a picture a parent set for them. They can show it or
	// another one (AvatarURL is what's on show); only a parent changes it.
	PhotoURL  string `json:"photo_url"`
	Role      string `json:"role"`
	Age       *int   `json:"age,omitempty"`
	Theme     string `json:"theme,omitempty"`
	LineColor string `json:"line_color,omitempty"`
	Color     string `json:"color,omitempty"`
	Paused    bool   `json:"paused"`
	// TodayLayout is how their Today screen lays out chores (TodayLayout*).
	TodayLayout string `json:"today_layout"`
	// BehavioursVisible lets them see the behaviour list on their own screens
	// and ask a parent for one (BehaviourRequest).
	BehavioursVisible bool   `json:"behaviours_visible"`
	HasPin            bool   `json:"has_pin"`
	PinHash           string `json:"-"`
	PinLength         int    `json:"pin_length,omitempty"` // digits in the PIN; 0 = no PIN or not known yet
	// PinFor lists what a kid's PIN is asked for (PinFor*); a parent sets it.
	// A parent's own PIN always locks their whole profile instead.
	PinFor PinActions `json:"pin_for"`
	// PinPictures: the PIN is tapped as pictures, each standing for a digit 1-9.
	PinPictures    bool      `json:"pin_pictures"`
	AuthProviders  []string  `json:"auth_providers"`
	SessionVersion int64     `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
}

// What a kid's PIN can be asked for, stored comma-separated in users.pin_for.
const (
	PinForOpen    = "open"    // opening the profile
	PinForRewards = "rewards" // choosing a reward, farm items included
	PinForCare    = "care"    // feeding, treats, play and free joy picks
	PinForGoals   = "goals"   // moving points in or out of a savings goal
	PinForAnimal  = "animal"  // renaming the farm animal, removing its picture
)

// PinActions is a set of PinFor* keys.
type PinActions []string

// DefaultPinActions is what a PIN is asked for until a parent says otherwise.
func DefaultPinActions() PinActions { return PinActions{PinForRewards} }

// ValidPinAction reports whether a is a known PinFor* key.
func ValidPinAction(a string) bool {
	switch a {
	case PinForOpen, PinForRewards, PinForCare, PinForGoals, PinForAnimal:
		return true
	}
	return false
}

// Value stores the set as comma-separated text.
func (p PinActions) Value() (driver.Value, error) { return strings.Join(p, ","), nil }

// Scan reads what Value stored.
func (p *PinActions) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("pin_for: unexpected %T", src)
	}
	*p = PinActions{}
	if s != "" {
		*p = strings.Split(s, ",")
	}
	return nil
}

// PinLocksProfile reports whether signing in as u asks for the PIN: always
// for parents and for anyone with a linked account (whose profile was never
// open to a tap), and for a kid when a parent chose so.
func (u *User) PinLocksProfile() bool {
	return u.HasPin && (u.Role == RoleAdmin || len(u.AuthProviders) > 0 || slices.Contains(u.PinFor, PinForOpen))
}

// PinNeededFor reports whether u has to enter their PIN to do action.
func (u *User) PinNeededFor(action string) bool {
	return u.HasPin && u.Role != RoleAdmin && slices.Contains(u.PinFor, action)
}

// ProfileReward is a reward on a kid's card on the profile screen, readable
// without signing in.
type ProfileReward struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
	Cost int    `json:"cost"` // at this person's own price
	// Saved: paid for in full from a savings goal, so getting it leaves the
	// spendable balance as it is.
	Saved bool `json:"saved"`
}

// Today screen layouts, stored in users.today_layout.
const (
	TodayLayoutList = "list" // the usual grouped list
	TodayLayoutGrid = "grid" // big cards in a grid, for tablets
	TodayLayoutBig  = "big"  // few, huge buttons for little kids
)

// ValidTodayLayout reports whether l is a known Today layout.
func ValidTodayLayout(l string) bool {
	return l == TodayLayoutList || l == TodayLayoutGrid || l == TodayLayoutBig
}

// Behaviour is a parent-defined behaviour worth a fixed number of points:
// positive for good behaviour, negative for misbehaviour. Applying one to a
// person writes a ReasonBehaviour ledger row.
type Behaviour struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Points    int    `json:"points"`
	SortOrder int    `json:"sort_order"`
	// ParentOnly: only a parent can give it; kids see it but can't ask.
	ParentOnly bool      `json:"parent_only"`
	CreatedAt  time.Time `json:"created_at"`
}

// BehaviourRequest is a person asking a parent for a behaviour's points. Name
// and Points are what the behaviour said when they asked; approving applies
// those.
type BehaviourRequest struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	BehaviourID *int64     `json:"behaviour_id,omitempty"` // nil once the behaviour is deleted
	Name        string     `json:"name"`
	Points      int        `json:"points"`
	Status      string     `json:"status"` // Request*
	ParentNote  string     `json:"parent_note"`
	CreatedAt   time.Time  `json:"created_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
	// CurrentPoints is what the behaviour is worth now; nil if deleted.
	CurrentPoints *int `json:"current_points,omitempty"`
	// Undone: approved, then the points were undone from the history.
	Undone bool `json:"undone"`
}

// BehaviourRequest statuses.
const (
	RequestPending  = "pending"
	RequestApproved = "approved"
	RequestDeclined = "declined"
)

// MaxPendingBehaviourRequests caps how many requests one person can have
// waiting; RecentRequestDays is how long decided ones stay on their screen.
const (
	MaxPendingBehaviourRequests = 10
	RecentRequestDays           = 7
)

// User roles. Admins manage the household *and* take part like everyone else
// (chores, points, rewards, streaks); the role only gates management actions.
const (
	RoleAdmin = "admin"
	RoleChild = "child"
)

// Skins, stored in users.theme. An empty theme means "not chosen"; the
// client resolves it by age.
const (
	ThemeSunroom = "sunroom"
	ThemeBlocks  = "blocks"
	ThemeTint    = "tint"
)

// ValidTheme reports whether t is one of the skins the API accepts.
func ValidTheme(t string) bool {
	return t == ThemeSunroom || t == ThemeBlocks || t == ThemeTint
}

// PersonColors are the keys stored in users.color, in assignment order.
// They are keys, not hex values: each theme defines its own shade.
var PersonColors = []string{"coral", "mint", "butter", "sky", "rose", "leaf", "lilac", "sand"}

// ValidPersonColor reports whether c is one of PersonColors.
func ValidPersonColor(c string) bool {
	for _, k := range PersonColors {
		if k == c {
			return true
		}
	}
	return false
}

// NextPersonColor picks a colour for a new person given the colours already
// in use: the first unused one in palette order, or once all are taken the
// least-used one (so assignment keeps cycling round-robin).
func NextPersonColor(used []string) string {
	counts := make(map[string]int, len(PersonColors))
	for _, c := range used {
		counts[c]++
	}
	best := PersonColors[0]
	for _, c := range PersonColors[1:] {
		if counts[c] < counts[best] {
			best = c
		}
	}
	return best
}

// UserIdentity is an external OIDC identity linked to a profile.
type UserIdentity struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	Provider    string     `json:"provider"`
	Subject     string     `json:"-"`
	Email       string     `json:"email,omitempty"`
	DisplayName string     `json:"display_name,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

// OIDCProvider is a single sign-on provider added from the admin UI.
// Scopes is space-separated; empty means "openid profile email".
type OIDCProvider struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Issuer       string    `json:"issuer"`
	ClientID     string    `json:"client_id"`
	ClientSecret string    `json:"-"`
	Scopes       string    `json:"scopes"`
	Prompt       string    `json:"prompt"`
	CreatedAt    time.Time `json:"created_at"`
}

type Chore struct {
	ID                 int64  `json:"id"`
	Title              string `json:"title"`
	Description        string `json:"description"`
	Category           string `json:"category"`
	Icon               string `json:"icon,omitempty"`
	PointsValue        int    `json:"points_value"`
	MissedPenaltyValue int    `json:"missed_penalty_value"`
	EstimatedMinutes   *int   `json:"estimated_minutes,omitempty"`
	RequiresApproval   bool   `json:"requires_approval"`
	RequiresPhoto      bool   `json:"requires_photo"`
	PhotoSource        string `json:"photo_source"`
	Source             string `json:"source"`
	ExternalID         string `json:"external_id,omitempty"`
	// AutoComplete marks a chore another app finishes through the API when
	// the work is really done. Only a parent (or an API token) may complete
	// or uncomplete it; the assignee cannot tick it themselves.
	AutoComplete bool      `json:"auto_complete"`
	TTSAudioURL  string    `json:"tts_audio_url,omitempty"`
	CreatedBy    int64     `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

type ChoreSchedule struct {
	ID                 int64   `json:"id"`
	ChoreID            int64   `json:"chore_id"`
	AssignedTo         int64   `json:"assigned_to"`
	AssignmentType     string  `json:"assignment_type"`
	FcfsGroupID        *string `json:"fcfs_group_id,omitempty"`
	DayOfWeek          *int    `json:"day_of_week,omitempty"`
	SpecificDate       *string `json:"specific_date,omitempty"`
	AvailableAt        *string `json:"available_at,omitempty"`
	PointsMultiplier   float64 `json:"points_multiplier"`
	StartDate          *string `json:"start_date,omitempty"`
	EndDate            *string `json:"end_date,omitempty"`
	RecurrenceInterval *int    `json:"recurrence_interval,omitempty"`
	RecurrenceStart    *string `json:"recurrence_start,omitempty"`
	DueBy              *string `json:"due_by,omitempty"`
	ExpiryPenalty      string  `json:"expiry_penalty"`
	ExpiryPenaltyValue int     `json:"expiry_penalty_value"`
	CreatedAt          string  `json:"created_at"`
}

// OwnChore is a chore a person added for themselves (Source "self"), with
// its schedules, as returned by GET /api/me/chores.
type OwnChore struct {
	Chore
	Schedules []ChoreSchedule `json:"schedules"`
	// Editable is false once a grown-up has changed it into something the
	// owner may not manage (points added, or a different category).
	Editable bool `json:"editable"`
}

type ChoreCompletion struct {
	ID              int64      `json:"id"`
	ChoreScheduleID int64      `json:"chore_schedule_id"`
	CompletedBy     int64      `json:"completed_by"`
	Status          string     `json:"status"` // approved, pending, rejected, excused
	PhotoURL        string     `json:"photo_url,omitempty"`
	ApprovedBy      *int64     `json:"approved_by,omitempty"`
	ApprovedAt      *time.Time `json:"approved_at,omitempty"`
	CompletedAt     time.Time  `json:"completed_at"`
	CompletionDate  string     `json:"completion_date"`
	// AIFeedback is the AI photo reviewer's note for the approving parent
	// (or, on an excused completion, the excuse reason).
	AIFeedback   string  `json:"ai_feedback,omitempty"`
	AIConfidence float64 `json:"ai_confidence,omitempty"`
	AIComplete   *bool   `json:"ai_complete,omitempty"`
	// UncompletedAt, when non-nil, marks a soft-deleted completion. The row
	// is preserved (photo + AI metadata + approval) so a kid can un-check and
	// re-check a chore without losing the approved state. Reader queries
	// exposing "is this done?" must treat non-nil UncompletedAt as not done.
	UncompletedAt *time.Time `json:"uncompleted_at,omitempty"`
	// LateTick marks a chore first ticked after its due time that day. It is
	// kept through un-ticking, re-ticking and approval, so the late rule
	// (ExpiryNoPoints, ExpiryPenalty) keeps applying.
	LateTick bool `json:"-"`
}

// --- Points & Rewards ---

type PointTransaction struct {
	ID             int64   `json:"id"`
	UserID         int64   `json:"user_id"`
	Amount         int     `json:"amount"`
	Reason         string  `json:"reason"`
	ReferenceID    *int64  `json:"reference_id,omitempty"`
	Note           string  `json:"note,omitempty"`
	IdempotencyKey *string `json:"idempotency_key,omitempty"`
	// ReversesID is set on a row written by Undo: the row it cancels.
	ReversesID *int64    `json:"reverses_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type Reward struct {
	ID            int64              `json:"id"`
	Name          string             `json:"name"`
	Description   string             `json:"description"`
	Icon          string             `json:"icon,omitempty"`
	Cost          int                `json:"cost"`
	EffectiveCost int                `json:"effective_cost"` // per-user cost (may differ from base cost)
	Stock         *int               `json:"stock,omitempty"`
	Active        bool               `json:"active"`
	Shareable     bool               `json:"shareable"`
	PetAction     string             `json:"pet_action,omitempty"` // "" or a pet-care action (feed, treat, play, accessory)
	PetItem       string             `json:"pet_item,omitempty"`   // the accessory an "accessory" reward gives
	CreatedBy     int64              `json:"created_by"`
	CreatedAt     time.Time          `json:"created_at"`
	Assignments   []RewardAssignment `json:"assignments,omitempty"`
}

type RewardAssignment struct {
	ID         int64 `json:"id"`
	RewardID   int64 `json:"reward_id"`
	UserID     int64 `json:"user_id"`
	CustomCost *int  `json:"custom_cost,omitempty"`
}

type RewardRedemption struct {
	ID          int64     `json:"id"`
	RewardID    int64     `json:"reward_id"`
	UserID      int64     `json:"user_id"`
	PointsSpent int       `json:"points_spent"`
	CreatedAt   time.Time `json:"created_at"`
}

// RewardCommitment represents a kid earmarking points toward a chosen reward.
// AmountSaved is derived from point_transactions referencing this commitment
// and is populated by the store layer (not stored on the row itself).
// SharedPoolID, when non-nil, marks this row as a kid's share of a pooled
// family goal — Pool is populated for caller convenience.
type RewardCommitment struct {
	ID                    int64                 `json:"id"`
	UserID                int64                 `json:"user_id"`
	RewardID              int64                 `json:"reward_id"`
	RewardName            string                `json:"reward_name,omitempty"`
	RewardIcon            string                `json:"reward_icon,omitempty"`
	TargetCost            int                   `json:"target_cost"`
	AmountSaved           int                   `json:"amount_saved"`
	AutoContributePercent int                   `json:"auto_contribute_percent"`
	Status                string                `json:"status"`
	SharedPoolID          *int64                `json:"shared_pool_id,omitempty"`
	Pool                  *SharedCommitmentPool `json:"pool,omitempty"`
	CreatedAt             time.Time             `json:"created_at"`
	RedeemedAt            *time.Time            `json:"redeemed_at,omitempty"`
	CancelledAt           *time.Time            `json:"cancelled_at,omitempty"`
}

// SharedCommitmentPool is the pooled save target multiple kids are
// contributing to. AmountSaved is the sum across active contributors.
type SharedCommitmentPool struct {
	ID           int64             `json:"id"`
	RewardID     int64             `json:"reward_id"`
	RewardName   string            `json:"reward_name,omitempty"`
	RewardIcon   string            `json:"reward_icon,omitempty"`
	TargetCost   int               `json:"target_cost"`
	AmountSaved  int               `json:"amount_saved"`
	Status       string            `json:"status"`
	Contributors []PoolContributor `json:"contributors,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	RedeemedAt   *time.Time        `json:"redeemed_at,omitempty"`
}

// PoolContributor is one kid's slice of a shared pool — populated for the UI
// leaderboard ("You: 75, Alice: 120, Bob: 50").
type PoolContributor struct {
	UserID      int64  `json:"user_id"`
	UserName    string `json:"user_name"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	AmountSaved int    `json:"amount_saved"`
}

// --- Pets ---

// Pet actions a reward can carry.
const (
	PetActionFeed      = "feed"
	PetActionTreat     = "treat"
	PetActionPlay      = "play"
	PetActionAccessory = "accessory"
	PetActionNewAnimal = "new_animal" // swap species (and coat); health, food and joy carry over
	PetActionRestyle   = "restyle"    // change coat colour
	PetActionDesign    = "design"     // draw or upload your own accessory
	PetActionPicture   = "picture"    // use your own picture as the animal (docs/custom-animals.md)
	PetActionGift      = "gift"       // send a treat to a friend family's animal (docs/friends.md)
	PetActionPlaydate  = "playdate"   // send your animal to play on a friend family's farm for the day
	PetActionCharacter = "character"  // become one ready-made character (PetItem names it, PetCharacters)
)

// PetCharacter is a ready-made character picture a "character" reward
// turns the animal into. The pictures ship with the server
// (internal/sprite/characters) and each is its own reward, so it costs
// what the parents set rather than the cheaper "picture" upload.
type PetCharacter struct {
	ID   string
	Name string
}

// PetCharacters are the characters a "character" reward can give, in the
// order they are offered.
var PetCharacters = []PetCharacter{
	{ID: "dragon", Name: "Dragon"},
	{ID: "gnome", Name: "Christmas gnome"},
	{ID: "hippogriff", Name: "Hippogriff"},
	{ID: "unicorn", Name: "Unicorn"},
	{ID: "yeti", Name: "Yeti"},
	{ID: "phoenix", Name: "Phoenix"},
	{ID: "griffin", Name: "Griffin"},
}

// PetCharacterName is the character's display name, or "" if id isn't one.
func PetCharacterName(id string) string {
	for _, c := range PetCharacters {
		if c.ID == id {
			return c.Name
		}
	}
	return ""
}

// PetSpriteFrames is the order of the frames in a custom animal's picture
// strip. A strip may stop early: a missing frame falls back to the first.
var PetSpriteFrames = []string{"stand", "walk1", "walk2", "sick", "lying", "happy"}

// ValidPetAction reports whether a is a pet action or empty (ordinary reward).
func ValidPetAction(a string) bool {
	switch a {
	case "", PetActionFeed, PetActionTreat, PetActionPlay, PetActionAccessory, PetActionNewAnimal, PetActionRestyle, PetActionDesign, PetActionPicture, PetActionGift, PetActionPlaydate, PetActionCharacter:
		return true
	}
	return false
}

// PetItems are the built-in accessories a pet can wear (drawn by the web app).
var PetItems = []string{
	"straw_hat", "cowboy_hat", "flower_crown", "crown", "party_hat", "top_hat", "beanie", "wizard_hat", "pirate_hat", "flower", "bow",
	"sunglasses", "round_glasses", "heart_glasses",
	"bandana", "scarf", "bell", "bowtie", "medal",
}

// PetItemSlots are where a custom emoji accessory ("e:<slot>:<emoji>") sits.
var PetItemSlots = []string{"head", "face", "neck"}

// ValidPetItem reports whether it is a built-in accessory, a custom emoji
// accessory "e:<slot>:<emoji>" (1-8 characters, no spaces), or a drawn one
// "img:<slot>:<hex id>".
func ValidPetItem(it string) bool {
	for _, v := range PetItems {
		if v == it {
			return true
		}
	}
	if rest, ok := strings.CutPrefix(it, "img:"); ok {
		slot, id, ok := strings.Cut(rest, ":")
		return ok && slices.Contains(PetItemSlots, slot) && validHexID(id)
	}
	rest, ok := strings.CutPrefix(it, "e:")
	if !ok {
		return false
	}
	slot, emoji, ok := strings.Cut(rest, ":")
	if !ok || !slices.Contains(PetItemSlots, slot) {
		return false
	}
	n := utf8.RuneCountInString(emoji)
	return n >= 1 && n <= 8 && !strings.ContainsAny(emoji, " \t\n:")
}

func validHexID(id string) bool {
	if len(id) < 16 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// PetColors are each species' coat colours; the first is the default.
var PetColors = map[string][]string{
	"horse":   {"chestnut", "black", "grey", "palomino"},
	"dog":     {"golden", "chocolate", "black", "white"},
	"cat":     {"ginger", "grey", "black", "white"},
	"chicken": {"white", "brown", "black", "golden"},
	"cow":     {"holstein", "jersey", "black", "red"},
	"pig":     {"pink", "black", "ginger", "spotted"},
	"sheep":   {"white", "cream", "brown", "black"},
	"goat":    {"white", "tan", "brown", "black"},
}

// ValidPetColor reports whether c is one of species' coat colours.
func ValidPetColor(species, c string) bool {
	return slices.Contains(PetColors[species], c)
}

// PetSpecies are the farm animals a person can adopt. Every pet lives on
// one shared family farm, so everyone sees how everyone's animal is doing.
var PetSpecies = []string{"horse", "dog", "cat", "chicken", "cow", "pig", "sheep", "goat"}

// ValidPetSpecies reports whether sp is one of PetSpecies.
func ValidPetSpecies(sp string) bool {
	for _, v := range PetSpecies {
		if v == sp {
			return true
		}
	}
	return false
}

// Pet is a person's optional companion. Chores keep it healthy; points buy
// food and play (pet-care rewards). Health can't be bought.
type Pet struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"user_id"`
	Name      string `json:"name"`
	Species   string `json:"species"`
	Health    int    `json:"health"`
	Fullness  int    `json:"fullness"`
	Joy       int    `json:"joy"`
	Color     string `json:"color,omitempty"`     // coat colour (PetColors); "" = default
	Accessory string `json:"accessory,omitempty"` // worn item, from Items
	// Sprite, when set, is the id of the person's own picture, shown in
	// place of the drawn animal (uploads/pets/<id>.png). Species and Color
	// are kept underneath: they are what friend families see.
	Sprite string `json:"sprite,omitempty"`
	// SpriteFrames is how many frames the picture holds side by side
	// (PetSpriteFrames order); 1 for a single picture.
	SpriteFrames int `json:"sprite_frames,omitempty"`
	// SpriteApproved: a parent has said the picture may be sent to friend
	// families. Cleared whenever the picture changes.
	SpriteApproved bool `json:"sprite_approved,omitempty"`
	// Character is set when the picture is a ready-made character from a
	// "character" reward (PetCharacters), so that reward can show as owned.
	Character string `json:"character,omitempty"`
	// SpriteData is set instead of Sprite for a friend family's animal:
	// its picture as a data: URL (it isn't a file on this server).
	SpriteData     string   `json:"sprite_data,omitempty"`
	Items          []string `json:"items"` // owned accessories
	LastMissedDate *string  `json:"last_missed_date,omitempty"`
	LastDayChecked string   `json:"last_day_checked"`
	// SickDays counts the nights in a row it ended sick after missed chores
	// (pet deaths, docs/pets.md). A day with every chore done, or ending
	// well, clears it; paused and chore-free days leave it as it is.
	SickDays  int       `json:"sick_days"`
	CreatedAt time.Time `json:"created_at"`

	// Computed on read.
	Mood string `json:"mood"` // hiding, very_sick, sick, hungry, bored, happy, content
	// HealedToday: all of today's chores are done, so Health already shows
	// the gain tonight's check will make real (pet.ShowToday).
	HealedToday bool `json:"healed_today,omitempty"`
	// DaysLeft: pet deaths are on, it's sick and today's chores aren't all
	// done; this many more nights ending sick after missed chores and it
	// dies (1 = tonight). 0 = not in danger.
	DaysLeft int  `json:"days_left,omitempty"`
	Hiding   bool `json:"hiding"` // missed chores yesterday and today's aren't done yet
	Sick     bool `json:"sick"`
	CanPlay  bool `json:"can_play"`

	// Visiting: a friend family's animal here on a playdate; Family says whose.
	Visiting bool   `json:"visiting,omitempty"`
	Family   string `json:"family,omitempty"`
	// FriendKey identifies a friend family's animal's owner (their
	// leaderboard key, "f<link>:<member>"), e.g. to send it a gift.
	FriendKey string `json:"friend_key,omitempty"`
	// Ribbon: the owner came first on last week's leaderboard, so the
	// animal wears the winner's ribbon this week.
	Ribbon bool `json:"ribbon,omitempty"`

	// Owner details for the shared farm view.
	OwnerName  string `json:"owner_name,omitempty"`
	OwnerColor string `json:"owner_color,omitempty"`

	// JoyPickPending: New rules only. Joy reached 100 and the owner hasn't
	// picked their free item yet.
	JoyPickPending bool `json:"joy_pick_pending,omitempty"`
	// TreatsUnlocked: New rules only. Joy just crossed up to the treat/play
	// unlock line and the owner hasn't opened the farm since (the farm
	// shows "Treats unlocked!" once). Cleared when joy drops below it.
	TreatsUnlocked bool `json:"treats_unlocked,omitempty"`
	// JoyItems: New rules only. The free joy items it has now, with when
	// each goes away, so the kid's farm can say "goes away in N days".
	JoyItems []PetFreeItem `json:"joy_items,omitempty"`
}

// PetFreeItem is what the farm shows of a free joy item (PetJoyItem): what
// it is and when it goes away. The look it replaced stays on the server.
type PetFreeItem struct {
	Kind      string     `json:"kind"`           // PetJoyKind*
	Item      string     `json:"item,omitempty"` // accessory, colour, character or species; empty for a picture
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// --- Farm pet rulesets ---

// Farm pet rulesets (the pets_ruleset setting). Switching keeps every
// animal's health, food and joy.
const (
	PetRulesetClassic = "classic" // the default: the nightly rules in docs/pets.md
	PetRulesetNew     = "new"     // per-completion health/food, joy and free items
)

// ValidPetRuleset reports whether r is a ruleset.
func ValidPetRuleset(r string) bool {
	return r == PetRulesetClassic || r == PetRulesetNew
}

// Free joy items a parent can offer when joy reaches 100 (PetNewRules.FreeJoyItems).
const (
	PetJoyHats        = "hats"
	PetJoyGlasses     = "glasses"
	PetJoyBandana     = "bandana"
	PetJoyFlowerCrown = "flower_crown"
	PetJoyCoat        = "coat"      // coat restyle
	PetJoyCharacter   = "character" // a ready-made character
	PetJoyAnimal      = "animal"    // a different animal
	PetJoyPicture     = "picture"   // your own picture
)

// PetJoyChoices are every free joy item choice, in display order.
var PetJoyChoices = []string{PetJoyHats, PetJoyGlasses, PetJoyBandana, PetJoyFlowerCrown, PetJoyCoat, PetJoyCharacter, PetJoyAnimal, PetJoyPicture}

// PetNewRules are the parent's tunables for the New ruleset. Drops are
// stored as positive amounts.
type PetNewRules struct {
	FullDayHealth      int      `json:"full_day_health"`      // health a full day of chores gives, spread over its completions
	ComebackMultiplier int      `json:"comeback_multiplier"`  // health gains are multiplied by this...
	ComebackBelow      int      `json:"comeback_below"`       // ...while health is below this
	StarveHealth       int      `json:"starve_health"`        // health lost a night with food at 0
	FullDayFood        int      `json:"full_day_food"`        // food a full day of chores gives
	NightlyFoodDrop    int      `json:"nightly_food_drop"`    // food lost every night
	JoyPositiveDay     int      `json:"joy_positive_day"`     // joy gained: behaviour net positive
	JoyNegativeDay     int      `json:"joy_negative_day"`     // joy lost: behaviour net negative
	JoyNeutralDay      int      `json:"joy_neutral_day"`      // joy lost: behaviour logged but net 0
	JoyResetAfterPick  int      `json:"joy_reset_after_pick"` // joy after a free item is picked
	TreatPlayUnlockJoy int      `json:"treat_play_unlock_joy"`
	TreatPlayCost      int      `json:"treat_play_cost"`
	JoyItemDays        int      `json:"joy_item_days"`  // days a free item lasts; 0 = forever
	FreeJoyItems       []string `json:"free_joy_items"` // PetJoyChoices a parent allows
}

// DefaultPetNewRules are the New ruleset's starting tunables.
func DefaultPetNewRules() PetNewRules {
	return PetNewRules{
		FullDayHealth:      15,
		ComebackMultiplier: 2,
		ComebackBelow:      40,
		StarveHealth:       5,
		FullDayFood:        20,
		NightlyFoodDrop:    10,
		JoyPositiveDay:     20,
		JoyNegativeDay:     20,
		JoyNeutralDay:      5,
		JoyResetAfterPick:  40,
		TreatPlayUnlockJoy: 80,
		TreatPlayCost:      10,
		JoyItemDays:        0,
		FreeJoyItems:       []string{PetJoyHats, PetJoyBandana, PetJoyGlasses, PetJoyFlowerCrown, PetJoyCoat},
	}
}

// MaxPetJoyItemDays caps PetNewRules.JoyItemDays.
const MaxPetJoyItemDays = 365

// Validate reports the first out-of-range tunable as a message for the
// parent, or "" if they're all fine.
func (r PetNewRules) Validate() string {
	ranges := []struct {
		name      string
		v, lo, hi int
	}{
		{"full_day_health", r.FullDayHealth, 0, 100},
		{"comeback_multiplier", r.ComebackMultiplier, 1, 5},
		{"comeback_below", r.ComebackBelow, 0, 100},
		{"starve_health", r.StarveHealth, 0, 100},
		{"full_day_food", r.FullDayFood, 0, 100},
		{"nightly_food_drop", r.NightlyFoodDrop, 0, 100},
		{"joy_positive_day", r.JoyPositiveDay, 0, 100},
		{"joy_negative_day", r.JoyNegativeDay, 0, 100},
		{"joy_neutral_day", r.JoyNeutralDay, 0, 100},
		{"joy_reset_after_pick", r.JoyResetAfterPick, 0, 99},
		{"treat_play_unlock_joy", r.TreatPlayUnlockJoy, 0, 100},
		{"treat_play_cost", r.TreatPlayCost, 0, 100},
		{"joy_item_days", r.JoyItemDays, 0, MaxPetJoyItemDays},
	}
	for _, c := range ranges {
		if c.v < c.lo || c.v > c.hi {
			return c.name + " must be " + strconv.Itoa(c.lo) + "-" + strconv.Itoa(c.hi)
		}
	}
	if len(r.FreeJoyItems) == 0 {
		return "free_joy_items needs at least one choice"
	}
	seen := map[string]bool{}
	for _, it := range r.FreeJoyItems {
		if !slices.Contains(PetJoyChoices, it) {
			return "free_joy_items: unknown choice " + it
		}
		if seen[it] {
			return "free_joy_items: " + it + " listed twice"
		}
		seen[it] = true
	}
	return ""
}

// PetRules is the farm's ruleset and, for New, its tunables (always filled
// with defaults so switching to New has sensible values).
type PetRules struct {
	Ruleset  string      `json:"ruleset"`
	NewRules PetNewRules `json:"new_rules"`
}

// IsNew reports whether the New ruleset is in force.
func (r PetRules) IsNew() bool { return r.Ruleset == PetRulesetNew }

// PetGrant is the health and food one chore completion gave an animal under
// the New rules, exactly as applied, so it can be taken back exactly once.
type PetGrant struct {
	ID           int64 `json:"id"`
	CompletionID int64 `json:"completion_id"`
	PetID        int64 `json:"pet_id"`
	UserID       int64 `json:"user_id"`
	HealthDelta  int   `json:"health_delta"`
	FoodDelta    int   `json:"food_delta"`
	// BaseHealth / BaseFood: the chore's part of the full day before the
	// comeback multiplier and clamping (what counts toward the day's cap).
	BaseHealth int       `json:"base_health"`
	BaseFood   int       `json:"base_food"`
	CreatedAt  time.Time `json:"created_at"`
}

// Kinds of free joy item (pet_joy_items.kind).
const (
	PetJoyKindAccessory = "accessory"
	PetJoyKindCoat      = "coat"
	PetJoyKindCharacter = "character"
	PetJoyKindAnimal    = "animal"
	PetJoyKindPicture   = "picture"
)

// ValidPetJoyKind reports whether k is a joy item kind.
func ValidPetJoyKind(k string) bool {
	switch k {
	case PetJoyKindAccessory, PetJoyKindCoat, PetJoyKindCharacter, PetJoyKindAnimal, PetJoyKindPicture:
		return true
	}
	return false
}

// PetLook is what an animal looked like before a free joy item changed it,
// so an expired item can put it back.
type PetLook struct {
	Species      string `json:"species,omitempty"`
	Color        string `json:"color,omitempty"`
	Accessory    string `json:"accessory,omitempty"`
	Sprite       string `json:"sprite,omitempty"`
	SpriteFrames int    `json:"sprite_frames,omitempty"`
	Character    string `json:"character,omitempty"`
	// SpriteApproved: the replaced picture had a parent's approval for
	// friend families, so it gets it back when restored.
	SpriteApproved bool `json:"sprite_approved,omitempty"`
}

// PetJoyAccessories are the accessories each accessory choice of
// PetNewRules.FreeJoyItems offers; the kid picks one of them.
var PetJoyAccessories = map[string][]string{
	PetJoyHats:        {"straw_hat", "cowboy_hat", "crown", "party_hat", "top_hat", "beanie", "wizard_hat", "pirate_hat"},
	PetJoyGlasses:     {"sunglasses", "round_glasses", "heart_glasses"},
	PetJoyBandana:     {"bandana"},
	PetJoyFlowerCrown: {"flower_crown"},
}

// PetJoyItem is a free item picked when joy reached 100 (New rules). Items
// bought with points are never recorded here and never expire.
type PetJoyItem struct {
	ID         int64      `json:"id"`
	PetID      int64      `json:"pet_id"`
	Kind       string     `json:"kind"` // PetJoyKind*
	Item       string     `json:"item"` // accessory, colour, character or species id; picture id
	Replaced   PetLook    `json:"replaced"`
	PickedAt   time.Time  `json:"picked_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"` // nil = forever
	RevertedAt *time.Time `json:"reverted_at,omitempty"`
}

// --- Streaks ---

type UserStreak struct {
	UserID            int64   `json:"user_id"`
	CurrentStreak     int     `json:"current_streak"`
	LongestStreak     int     `json:"longest_streak"`
	StreakStartDate   *string `json:"streak_start_date,omitempty"`
	LastCompletedDate *string `json:"last_completed_date,omitempty"`
}

type StreakReward struct {
	ID          int64  `json:"id"`
	StreakDays  int    `json:"streak_days"`
	BonusPoints int    `json:"bonus_points"`
	Label       string `json:"label"`
	// CreatedOn is the day the milestone was added. Runs that had already
	// passed it by then aren't paid for it.
	CreatedOn string `json:"-"`
}

// StreakBonus is a streak milestone that was just paid.
type StreakBonus struct {
	UserID int64
	Reward StreakReward
	Date   string // the day the milestone was reached
}

// --- Decay ---

type UserDecayConfig struct {
	UserID             int64      `json:"user_id"`
	Enabled            bool       `json:"enabled"`
	DecayRate          int        `json:"decay_rate"`
	DecayIntervalHours int        `json:"decay_interval_hours"`
	LastDecayAt        *time.Time `json:"last_decay_at,omitempty"`
}

// --- Chore Triggers ---

type ChoreTrigger struct {
	ID                 int64   `json:"id"`
	UUID               string  `json:"uuid"`
	ChoreID            int64   `json:"chore_id"`
	DefaultAssignedTo  *int64  `json:"default_assigned_to,omitempty"`
	DefaultDueBy       *string `json:"default_due_by,omitempty"`
	DefaultAvailableAt *string `json:"default_available_at,omitempty"`
	Enabled            bool    `json:"enabled"`
	CooldownMinutes    int     `json:"cooldown_minutes"`
	AssignmentType     string  `json:"assignment_type"`
	AllowRepeat        bool    `json:"allow_repeat"`
	LastTriggeredAt    *string `json:"last_triggered_at,omitempty"`
	CreatedAt          string  `json:"created_at"`
}

// --- Triggerable Chore (HA integration discovery) ---

type TriggerableChoreInfo struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Icon        string `json:"icon,omitempty"`
	PointsValue int    `json:"points_value"`
}

type TriggerInfo struct {
	ID                  int64   `json:"id"`
	UUID                string  `json:"uuid"`
	DefaultAssignedTo   *int64  `json:"default_assigned_to,omitempty"`
	DefaultAssignedName string  `json:"default_assigned_name,omitempty"`
	DefaultDueBy        *string `json:"default_due_by,omitempty"`
	DefaultAvailableAt  *string `json:"default_available_at,omitempty"`
	Enabled             bool    `json:"enabled"`
	CooldownMinutes     int     `json:"cooldown_minutes"`
}

type TriggerableChore struct {
	TriggerableChoreInfo
	Triggers []TriggerInfo `json:"triggers"`
}

// --- API Tokens ---

type APIToken struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	TokenHash  string     `json:"-"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	Revoked    bool       `json:"revoked"`
	CreatedAt  time.Time  `json:"created_at"`
}

// --- Webhooks ---

type Webhook struct {
	ID        int64     `json:"id"`
	URL       string    `json:"url"`
	Secret    string    `json:"secret,omitempty"`
	Events    string    `json:"events"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

type WebhookDelivery struct {
	ID           int64     `json:"id"`
	WebhookID    int64     `json:"webhook_id"`
	Event        string    `json:"event"`
	Payload      string    `json:"payload"`
	StatusCode   *int      `json:"status_code,omitempty"`
	ResponseBody string    `json:"response_body,omitempty"`
	Error        string    `json:"error,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// ScheduledChore is a denormalized view returned by the chores-for-user endpoint.
type ScheduledChore struct {
	ScheduleID         int64      `json:"schedule_id"`
	ChoreID            int64      `json:"chore_id"`
	Title              string     `json:"title"`
	Description        string     `json:"description"`
	Category           string     `json:"category"`
	Icon               string     `json:"icon,omitempty"`
	PointsValue        int        `json:"points_value"`
	MissedPenaltyValue int        `json:"missed_penalty_value"`
	EstimatedMinutes   *int       `json:"estimated_minutes,omitempty"`
	RequiresApproval   bool       `json:"requires_approval"`
	RequiresPhoto      bool       `json:"requires_photo"`
	PhotoSource        string     `json:"photo_source"`
	AutoComplete       bool       `json:"auto_complete"`
	AssignmentType     string     `json:"assignment_type"`
	AvailableAt        *string    `json:"available_at,omitempty"`
	DueBy              *string    `json:"due_by,omitempty"`
	ExpiryPenalty      string     `json:"expiry_penalty"`
	ExpiryPenaltyValue int        `json:"expiry_penalty_value"`
	Available          bool       `json:"available"`
	Expired            bool       `json:"expired"`
	Completed          bool       `json:"completed"`
	CompletionID       *int64     `json:"completion_id,omitempty"`
	CompletedAt        *time.Time `json:"completed_at,omitempty"`
	PhotoURL           *string    `json:"photo_url,omitempty"`
	CompletionStatus   *string    `json:"completion_status,omitempty"`
	AIFeedback         *string    `json:"ai_feedback,omitempty"`
	CompletedByName    string     `json:"completed_by_name,omitempty"`
	CompletedBySibling bool       `json:"completed_by_sibling,omitempty"`
	TTSAudioURL        string     `json:"tts_audio_url,omitempty"`
	Date               string     `json:"date"`
	// Holiday is the name of the holiday this day is in for this person.
	Holiday string `json:"holiday,omitempty"`
	// NoPenalties: missing the chore that day costs nothing and doesn't
	// break a streak (the holiday's "No penalties" switch).
	NoPenalties bool `json:"no_penalties,omitempty"`
}

// The weekend day whose weekly chores a holiday's weekdays use.
const (
	HolidaySaturday = "saturday"
	HolidaySunday   = "sunday"
)

// Holiday replaces Monday-to-Friday weekly chores with a weekend day's, from
// StartDate to EndDate inclusive.
type Holiday struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	UseDay    string `json:"use_day"`
	// NoPenalties covers every day of the holiday, weekends included.
	NoPenalties bool    `json:"no_penalties"`
	Everyone    bool    `json:"everyone"`
	UserIDs     []int64 `json:"user_ids"` // when not Everyone
	// SkipChoreIDs are weekend-only chores that don't repeat on weekdays.
	SkipChoreIDs []int64 `json:"skip_chore_ids"`
}

// IsDone reports whether the chore counts as done for its day: ticked
// (approved or waiting for a grown-up), excused, or a first-come chore a
// sibling took. A rejected try doesn't count.
func (c ScheduledChore) IsDone() bool {
	if c.CompletedBySibling {
		return true
	}
	return c.Completed && (c.CompletionStatus == nil || *c.CompletionStatus != StatusRejected)
}

// IsSignedOff reports whether the chore is done with nothing left for a
// grown-up to check: approved or excused.
func (c ScheduledChore) IsSignedOff() bool {
	return c.Completed && c.CompletionStatus != nil &&
		(*c.CompletionStatus == StatusApproved || *c.CompletionStatus == StatusExcused)
}

// PossiblePoints is the most a person can earn from their scheduled chores
// on a day and across its Monday-to-Sunday week (admin Chores tab).
type PossiblePoints struct {
	UserID int64 `json:"user_id"`
	Today  int   `json:"today"`
	Week   int   `json:"week"`
}

// AIReviewResult is an AI photo review: advice for a parent, never a verdict.
type AIReviewResult struct {
	Complete   bool    `json:"complete"`
	Confidence float64 `json:"confidence"`
	Feedback   string  `json:"feedback"`
}

// --- Leaderboard & friend families (docs/friends.md) ---

// ScoreDay is one person's chores on one day, counted for the leaderboard:
// Done out of Assigned chores, the same in the chores' point values
// (DonePoints out of AssignedPoints, which is what the percentage is made
// from), and Bonus chores counted on the side. A Paused day is left out of
// the score.
type ScoreDay struct {
	Date           string `json:"date"`
	Assigned       int    `json:"assigned"`
	Done           int    `json:"done"`
	Bonus          int    `json:"bonus"`
	AssignedPoints int    `json:"assigned_points"`
	DonePoints     int    `json:"done_points"`
	Paused         bool   `json:"paused,omitempty"`
}

// Friend link statuses.
const (
	FriendStatusWaiting        = "waiting"         // invite made, the other family hasn't joined yet
	FriendStatusPendingConfirm = "pending_confirm" // another family joined; waiting for a parent here to confirm
	FriendStatusActive         = "active"
	FriendStatusEnded          = "ended" // the other family unlinked
)

// FriendLink is a link to another family's OpenChore, kept through a hub.
type FriendLink struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
	Side   string `json:"-"` // "a" made the invite, "b" joined with it
	// ShowPictures: a parent here has chosen to show this family's custom
	// animal pictures. Off by default; without it they are not even kept.
	ShowPictures bool `json:"show_pictures"`
	// GoalWeek / GoalTarget: the team goal this household has put forward
	// (or agreed to) with this family: for the week starting GoalWeek, the
	// two families aim to average GoalTarget together. It counts once the
	// other family's snapshot carries the same goal.
	GoalWeek   string `json:"-"`
	GoalTarget int    `json:"-"`
	// AllowVisits: take gifts and playdates from this family (on unless a
	// parent turns it off).
	AllowVisits   bool       `json:"allow_visits"`
	HubURL        string     `json:"hub_url"`
	HubLink       string     `json:"-"`
	Token         string     `json:"-"`
	Secret        string     `json:"-"`
	Invite        string     `json:"invite,omitempty"`
	InviteExpires *time.Time `json:"invite_expires,omitempty"`
	PeerName      string     `json:"peer_name"`
	Snapshot      string     `json:"-"`
	SnapshotAt    *time.Time `json:"snapshot_at,omitempty"`
	LastSyncAt    *time.Time `json:"last_sync_at,omitempty"`
	LastError     string     `json:"last_error,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// FriendSnapshot is what one family sends another: the people a parent chose
// to share with that family, with their weekly score and chore counts,
// streak and farm animal. It carries only what the other family's screens
// show: never chore names, photos, point values, point balances, rewards, a
// day-by-day breakdown or the animal's health numbers.
type FriendSnapshot struct {
	Version     int            `json:"version"`
	Family      string         `json:"family"`
	GeneratedAt time.Time      `json:"generated_at"`
	Today       string         `json:"today"`             // the sender's date, in its own time zone
	Pending     bool           `json:"pending,omitempty"` // true while the sender hasn't confirmed the link yet
	Members     []FriendMember `json:"members"`
	// Team is this family's side of family-versus-family and team goals:
	// how the people it shares with this link are doing together.
	Team []FriendTeamWeek `json:"team,omitempty"`
	// Goal is the team goal this family has put forward or agreed to.
	Goal *FriendGoal `json:"goal,omitempty"`
	// NoVisits: this family isn't taking gifts or playdates from the
	// receiver, so there is no point sending (or charging for) one.
	NoVisits bool `json:"no_visits,omitempty"`
	// Sends are the gifts and playdates people here sent this family in the
	// last two days. The receiver applies each once, by ID.
	Sends []FriendSend `json:"sends,omitempty"`
	// Accepted lists the receiver's people (by their FriendMember.ID) that
	// the sender has chosen to show, so each parent can see whether the
	// other side has picked a kid up yet.
	Accepted []string `json:"accepted"`
}

type FriendMember struct {
	ID     string `json:"id"` // stable within the sending family
	Name   string `json:"name"`
	Color  string `json:"color,omitempty"`
	Streak int    `json:"streak"`
	Paused bool   `json:"paused,omitempty"`
	// Weeks holds this week and last week (the sender's own weeks).
	Weeks []FriendWeek `json:"weeks"`
	Pet   *FriendPet   `json:"pet,omitempty"`
}

// FriendTeamWeek is a family's week as a team: how many of the people it
// shares had chores, and their scores added up (each a share, 0 to 10000).
// The team's score is ShareSum / People.
type FriendTeamWeek struct {
	Start    string `json:"start"` // the Monday, YYYY-MM-DD
	People   int    `json:"people"`
	ShareSum int    `json:"share_sum"`
}

// FriendGoal is a team goal: for the week starting Start, the two families
// together aim to average Target (a score, 1 to 100).
type FriendGoal struct {
	Start  string `json:"start"`
	Target int    `json:"target"`
}

// FriendSend is a gift (a treat for one of the receiver's animals) or a
// playdate (the sender's animal visits the receiver's farm for the day).
type FriendSend struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`         // PetActionGift or PetActionPlaydate
	From string `json:"from"`         // the sender, by their FriendMember.ID
	To   string `json:"to,omitempty"` // gift: whose animal, by the receiver's FriendMember.ID
	Day  string `json:"day"`          // the sender's date
}

// FriendGift is a treat that arrived today for one of this household's animals.
type FriendGift struct {
	ToUserID int64  `json:"to_user_id"`
	From     string `json:"from"`
	Family   string `json:"family"`
}

// FriendWeek is one person's week as sent to a friend family: how many
// chores, and the score as a share (0 to 10000, score.ShareScale). The point
// values the share was worked out from stay at home.
type FriendWeek struct {
	Start    string `json:"start"` // the Monday, YYYY-MM-DD
	Assigned int    `json:"assigned"`
	Done     int    `json:"done"`
	Bonus    int    `json:"bonus"`
	Share    int    `json:"share"`
}

// PetGrave is where a farm animal that died is remembered: a tombstone with
// its name on the farm (pet deaths, docs/pets.md).
type PetGrave struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	Name       string    `json:"name"`
	Species    string    `json:"species"`
	Color      string    `json:"color,omitempty"`
	AdoptedOn  string    `json:"adopted_on"`
	DiedOn     string    `json:"died_on"`
	CreatedAt  time.Time `json:"created_at"`
	OwnerName  string    `json:"owner_name,omitempty"`
	OwnerColor string    `json:"owner_color,omitempty"`
}

// FriendPet is a farm animal as shown to a friend family, in its real state:
// how it looks and how it's doing, without the health, food and joy numbers.
type FriendPet struct {
	Name      string `json:"name"`
	Species   string `json:"species"`
	Color     string `json:"color,omitempty"`
	Accessory string `json:"accessory,omitempty"`
	Mood      string `json:"mood"`
	Hiding    bool   `json:"hiding"`
	Sick      bool   `json:"sick"`
	// Picture is the animal's custom picture, sent only when a parent in
	// the sending family approved it for sharing. PNG data (a strip of
	// Frames square frames); the receiving server re-checks and re-encodes
	// it, and only keeps it if a parent there chose to show pictures.
	Picture []byte `json:"picture,omitempty"`
	Frames  int    `json:"frames,omitempty"`
}

// Wallpaper is one background picture for the wall display. ID is opaque:
// clients never send paths or addresses.
type Wallpaper struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Credit string `json:"credit"`
}

// WallSettings is what the wall display needs to draw itself
// (GET /api/wallpapers, public).
type WallSettings struct {
	// Style: classic (doors) or wallpaper.
	Style string `json:"style"`
	// Source: bundled or bing. Wallpapers are the bundled set while Bing
	// has nothing cached.
	Source     string      `json:"source"`
	Wallpapers []Wallpaper `json:"wallpapers"`
	// HiddenPeople are the people left off the wall's chore list.
	HiddenPeople []int64 `json:"hidden_people"`
	// Sleep is the overnight dim/black schedule; the wall applies it on its own clock.
	Sleep WallSleep `json:"sleep"`
	// BehaviourBadges: for each person a parent chose to show, one number
	// from today's behaviour points. Never names, never anyone left Hidden.
	BehaviourBadges []BehaviourBadge `json:"behaviour_badges"`
}

// Wall modes for a person's behaviour badge.
const (
	WallBadgeNet      = "net"
	WallBadgePositive = "positive"
	WallBadgeHidden   = "hidden"
)

// BehaviourBadge is the one number the wall shows next to a person.
type BehaviourBadge struct {
	UserID int64  `json:"user_id"`
	Mode   string `json:"mode"` // net or positive
	Value  int    `json:"value"`
}

// BehaviourGoal is a person's daily target (Manage -> Settings -> Behaviour
// points). Target 0 is off.
type BehaviourGoal struct {
	UserID        int64  `json:"user_id"`
	Target        int    `json:"target"`
	Bonus         int    `json:"bonus"`
	IncludeChores bool   `json:"include_chores"`
	WallMode      string `json:"wall_mode"`
}

// BehaviourLogEntry is one behaviour given today, with how many times.
type BehaviourLogEntry struct {
	Name   string `json:"name"`
	Count  int    `json:"count"`
	Points int    `json:"points"`
}

// BehaviourToday is a person's behaviour day so far (family time zone).
type BehaviourToday struct {
	Date     string              `json:"date"`
	Positive int                 `json:"positive"`
	Negative int                 `json:"negative"` // zero or less
	Net      int                 `json:"net"`
	Log      []BehaviourLogEntry `json:"log"`
	Target   int                 `json:"target"` // 0: no target
	Bonus    int                 `json:"bonus"`
	// Counted is what the target is measured on: behaviour net, plus
	// chore points when the goal includes them.
	Counted       int  `json:"counted"`
	IncludeChores bool `json:"include_chores"`
	BonusPaid     bool `json:"bonus_paid"`
}

// BonusStatus tells a parent whether today's paid bonus no longer matches
// the day (an undo or a negative behaviour took the person under target).
type BonusStatus struct {
	Date        string `json:"date"`
	Target      int    `json:"target"`
	Counted     int    `json:"counted"`
	BonusAmount int    `json:"bonus_amount"`
	BonusTxnID  int64  `json:"bonus_transaction_id,omitempty"`
	Paid        bool   `json:"paid"`
	BelowTarget bool   `json:"below_target"` // paid, but now under the target
}

// WallSleep: when the wall dims in the evening and goes black overnight.
// Times are "HH:MM". Weekend covers Friday and Saturday nights.
type WallSleep struct {
	Enabled      bool   `json:"enabled"`
	Start        string `json:"start"`
	Wake         string `json:"wake"`
	WeekendStart string `json:"weekend_start"`
	WeekendWake  string `json:"weekend_wake"`
	Dim          bool   `json:"dim"`
	DimStart     string `json:"dim_start"`
}

// WallPrefs is what one person's wall choices are: whether they are listed on
// the wall, and whether their own screen shows the word and joke.
type WallPrefs struct {
	UserID     int64 `json:"user_id"`
	ShowOnWall bool  `json:"show_on_wall"`
	ShowExtras bool  `json:"show_extras"`
}

// CalendarFeed is a read-only iCal subscription. Its address is a secret:
// it is accepted from a parent and never sent back or logged.
type CalendarFeed struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
	Color string `json:"color"`
	// UserID is whose calendar it is; nil means the whole family's.
	UserID  *int64 `json:"user_id"`
	URL     string `json:"-"`
	Enabled bool   `json:"enabled"`
	// LastOKAt is when it was last read; LastError why the latest try failed.
	LastOKAt  *time.Time `json:"last_ok_at"`
	LastError string     `json:"last_error"`
}

// CalendarEvent is one occurrence of an event. Timed events carry Start and
// End; all-day ones only the dates. EndDate is the last day it covers.
type CalendarEvent struct {
	Title     string     `json:"title"`
	AllDay    bool       `json:"all_day"`
	Start     *time.Time `json:"start,omitempty"`
	End       *time.Time `json:"end,omitempty"`
	StartDate string     `json:"start_date"`
	EndDate   string     `json:"end_date"`
	Color     string     `json:"color"`
	UserID    *int64     `json:"user_id"`
}

// CalendarView is the events from today through the next six days.
type CalendarView struct {
	// Visible is false for a person whose screen doesn't show the calendar.
	Visible bool   `json:"visible"`
	Today   string `json:"today"`
	// Configured: at least one of the feeds this view draws on is enabled.
	Configured bool `json:"configured"`
	// Stale: a feed couldn't be read lately, so events may be out of date.
	Stale  bool            `json:"stale"`
	Events []CalendarEvent `json:"events"`
}

// CalendarViewer is whether a person's own screen shows the calendar.
type CalendarViewer struct {
	UserID  int64 `json:"user_id"`
	Visible bool  `json:"visible"`
}

// WallWord is the word of the day: a word a child aged 7-8 can learn.
type WallWord struct {
	Word    string `json:"word"`
	Part    string `json:"part"`
	Meaning string `json:"meaning"`
	Example string `json:"example"`
}

// WallFun is the day's joke or riddle. Answer is empty for a joke whose
// punchline is part of its text, and left out while answers are locked.
type WallFun struct {
	Kind   string `json:"kind"` // "joke" or "riddle"
	Text   string `json:"text"`
	Answer string `json:"answer,omitempty"`
	// HasAnswer is true when there is an answer or punchline to tap for, even
	// while the server is holding it back.
	HasAnswer bool `json:"has_answer"`
}

// WallDailyRow is one saved wall text with where it came from.
type WallDailyRow struct {
	Payload   string
	Source    string // "ai" or "bundled"
	Tokens    int
	CreatedAt string
}

// WallRunResult says how each part of a daily write went.
type WallRunResult struct {
	Summary string `json:"summary"` // written, off, no_ai, no_people, kept or failed
	Word    string `json:"word"`
	Fun     string `json:"fun"`
	Error   string `json:"error,omitempty"`
}

// WallRegenerateResult answers a parent's Regenerate on the wall note.
type WallRegenerateResult struct {
	Wall         WallAI `json:"wall"`
	RewritesLeft int    `json:"rewrites_left"`
}

// WallAI is what the wall page shows beyond chores and the calendar. Each
// part is nil when it was not written, and the page then leaves it out.
type WallAI struct {
	Day     string    `json:"day"`
	Summary string    `json:"summary,omitempty"`
	Word    *WallWord `json:"word,omitempty"`
	Fun     *WallFun  `json:"fun,omitempty"`
	// FunToday is every joke and riddle shown today, oldest first; the last
	// is Fun. It starts again at the family's midnight. Answers follow the
	// same lock as Fun's.
	FunToday []WallFun `json:"fun_today,omitempty"`
	// NewPerDay is the household's daily limit on New one from the wall and
	// kid screens (0: only a signed-in parent can), and NewLeft what is left
	// of it today. Parents have no limit.
	NewPerDay int `json:"new_per_day"`
	NewLeft   int `json:"new_left"`
	// RewritesPerDay is the household's daily limit on the wall's
	// Regenerate for the note (0: hidden), RewritesLeft what is left of it
	// today, and AIConfigured whether the note can be rewritten at all (AI set
	// up and the note switched on). The wall runs signed out, so anyone at it
	// may use the button within the limit.
	RewritesPerDay int  `json:"summary_rewrites_per_day"`
	RewritesLeft   int  `json:"summary_rewrites_left"`
	AIConfigured   bool `json:"ai_configured"`
	// AutoWrite is false when the household turned automatic writing off:
	// the wall then offers Write until someone writes the day's note.
	AutoWrite bool `json:"auto_write"`
	// RevealOpen: answers may be shown now. OpensAt is the time of day
	// ("15:04") when the rule is "after a time".
	RevealOpen bool   `json:"reveal_open"`
	RevealMode string `json:"reveal_mode"`
	OpensAt    string `json:"opens_at,omitempty"`
}

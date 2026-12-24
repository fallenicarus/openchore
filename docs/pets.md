# Farm pets

An optional feature (off by default): each person can adopt one farm animal
(horse, dog, cat, chicken, cow, pig, sheep or goat). All the animals live on
one shared family farm that everyone sees on their Today screen, so whose
animal is sick or hiding is no secret.

Turn it on in **Manage → Settings → Farm pets** (or `PUT /api/admin/pets`,
or the `set_farm_pets` MCP tool). The first time, a starter set of pet-care
rewards is added to the store: Feed, Treat, Play, five accessories, Restyle coat
and New animal.

## Rules for contributors

Rules in `internal/pet`, daily checker `internal/webhook/pets.go`, API `internal/api/pets.go`. Points never buy health. A person can show their own picture in place of the drawn animal (`pet_action` `picture`, `pets.sprite`, `docs/custom-animals.md`); it goes to a friend family only if a parent approved it (`sprite_approved`) and the receiving parent turned on `show_pictures` for that link, and it is re-checked on arrival (`internal/sprite`). Pet care is an ordinary reward with `pet_action`; check pet rules in `checkPetReward` *before* `RedeemReward` so a refusal costs nothing. Optional pet deaths (`pets_death_days`, off by default): the checker counts `pets.sick_days` (nights ending sick after missed chores; a day with every chore done resets it) and `BuryPet` swaps the animal for a `pet_graves` row. Never let a death happen without a night's warning: caps go with the settings in `SetPetSettings`, a multi-day catch-up can't kill, and `SavePetDay`/`BuryPet` are guarded on the `sick_days` the check read. Rulesets: `pets_ruleset` (`classic`, the default, or `new`) and the New tunables `pets_new_rules` (JSON `model.PetNewRules`) are read only through `pet.Rules(ctx, store)`; branch on `.IsNew()` and leave Classic untouched. New-rule health/food from a completion goes through `store.ApplyPetGrant`/`RevertPetGrant` (`pet_completion_grants`, one per completion, amounts as applied plus the base share) so it reverses exactly once; `pet.CompletionShare` splits what's left of the full day (`store.PetGrantedOn`, base shares) over the counted chores not yet granted, leaving out first-come chores a sibling took, so a kid's day never goes past the full-day setting; excused completions are granted like ticks (`Excuse` handler); free joy items are recorded in `pet_joy_items` with the look they replaced. New-rule logic lives in `internal/pet/newrules.go` (shares, nights), `internal/webhook/petsnew.go` (nightly check, joy item expiry) and `internal/api/petrules.go` (grants on tick/un-tick/reject/undo, `POST /api/me/pet/joy-pick`, treats/play paid with joy, a treat refused below `VerySickBelow`, `POST /api/me/pet/treats-seen`). `pets.treats_unlocked` is the "Treats unlocked!" notice: raised by the New nightly check when joy crosses up to `treat_play_unlock_joy`, cleared when joy ends below it, when joy is spent or a free pick is claimed, and by `treats-seen` when the kid opens the farm. Under New nothing hides: switching to New clears `pets.last_missed_date` (in `SetPetRules`), the New nightly check clears it too, and the farm never reports hiding under New. Under New no death or burial path may run, points never buy health, food or joy, and a picture a free item replaced is kept on disk until that item expires (`store.PetImageInUse`). The kid's side mirrors the share split and joy-care rules in `web/src/pages/kid/farm/petRules.data.ts` (display only: the server decides); keep them in step with `internal/pet/newrules.go`. The parent's tunables form lives in `web/src/components/admin/FarmPetsSection.tsx` with its ranges in `FarmPetsSection.data.ts` (keep in step with `PetNewRules.Validate`). Points never buy health under either ruleset.

## The one rule

**Chores keep the animal healthy; points only buy food, play and
accessories.** Health can't be bought, so the pet is never a way to pay your
way out of chores.

Under the New ruleset (below) points don't buy food or joy either: they're
only for looks (accessories, coats, pictures, characters, a new animal).

## Rulesets: Classic and New

A parent picks the ruleset under **Manage → Settings → Farm pets → Rules**
(or `PUT /api/admin/pets` with `ruleset`):

- **Classic** (the default): missed chores cost health, food and joy are
  bought with points. Everything from "How it changes" to "Pet deaths" below
  is Classic.
- **New**: chores feed and heal, behaviour drives joy, points only for
  rewards.

Switching keeps every animal's current health, food and joy; nothing is
reset or replayed. Switching to New brings a hiding animal straight out.

### The New rules

The numbers are the defaults; each can be changed under Settings (shown only
while New is chosen) or with `new_rules` on `PUT /api/admin/pets`. The server
checks every value and refuses the save with a message if one is out of range.

**Health**

- Each Must-do and Every-day chore gives its **share** of a full day's
  health the moment it's ticked (done, waiting for a grown-up, or excused).
  A full day adds up to exactly **15** and never more. Shares are split
  evenly, earliest due first, so 15 over 4 chores is 4, 4, 4, 3. (Strictly:
  what's left of the 15 after today's earlier ticks is split over the chores
  not ticked yet, which comes to the same thing unless the day's chores
  change.)
- **Comeback**: while health is below **40**, health shares count **×2**, so
  a very sick animal is back on its feet in about two full days.
- The only health loss: **−5** for a night that ends with the food bowl at 0.
- Missed chores cost nothing, and **nothing hides or dies** under New (the
  death setting doesn't apply and the farm shows no countdown).

**Food**

- Chores fill the bowl the same way: a full day gives **20**, shared out like
  health (no comeback bonus).
- Food drops by **10** every night.
- Feed rewards are hidden and refused: food can't be bought.

**Joy**

- Each night joy follows that day's behaviour total (Manage → Behaviours):
  net positive **+20**, net negative **−20**, logged but evening out **−5**,
  nothing logged: no change.
- At **100** the kid gets a **free gift** to pick (the farm shows "Joy is
  full! Pick a free gift"). Joy stays at 100 until they pick, then drops to
  **40**.
- **Treats and play** unlock at **80** joy and cost **10** joy each, never
  points or food. They're locked while a free gift is waiting. Both are
  refused while the animal is very sick (health below 15).
- When joy climbs past **80** from below, the farm (and the farm card on
  Today) shows a pulsing **"Treats unlocked! 🍪"** once. Opening the farm
  takes it down; it comes back only after joy drops below 80 and climbs
  past it again. It never shows while a free gift is waiting (that prompt
  wins).
- Friend gifts and playdates are hidden and refused.

**Free gifts**

A parent ticks which gifts are allowed (at least one): hats, glasses, bandana,
flower crown (the default set, with a new coat colour), a ready-made
character, a different animal, or the kid's own picture. The kid picks one
from those, with the same pickers as the rewards.

**Free items last N days (0 = forever)**: the default is 0, so a gift is
kept. With a number set, each gift shows "goes away in N days" on the farm,
and when time's up the nightly check puts back exactly what it replaced (the
previous accessory, coat, animal or picture). Things bought with points never
expire.

**Judgement calls**

- An **excused** chore counts as done for the animal: it gives its share
  like a tick, so a day with an excuse still reaches the full total. Taking
  the excuse away takes the share back.
- A **first-come** chore a brother or sister has taken drops out of the
  other kids' split, so their remaining chores give a bit more and the day
  still adds up to the full total. Shares already given stay as they were,
  and if the chore comes free again later nothing is re-done: the day never
  goes over the full total.
- A share is **fixed when the chore is ticked**: adding or removing chores
  later in the day doesn't change what earlier ticks gave. Un-ticking,
  rejecting or undoing a chore takes back exactly what it gave, once.
- A late tick for an earlier day, Optional and Bonus chores give nothing.
- A paused person's animal doesn't change overnight.

## How it changes

Each night (the checker runs every 15 minutes and handles each finished day
once, catching up at most 7 days after downtime), for every animal:

| What happened that day | Effect |
| --- | --- |
| Every day | Food −20, Joy −15 |
| All Must-do / Every-day chores done | Health +15 |
| No chores that count that day | Health +5 |
| Chores missed | Health −10 per missed chore (at most −30), and it **hides** |
| Food ran out | Health −10 |
| Person paused | Nothing changes |

**Today's gain shows straight away.** As soon as every Must-do and Every-day
chore for today is done, the animal is shown with the +15 health that tonight's
check will give it, so a sick animal perks up when the kid finishes rather
than the next morning. It is only a preview: un-ticking a chore or a rejection
takes it away again, and the nightly check is still what records it (nothing
is counted twice). If the food will run out tonight, the preview also takes
off the −10 for that, so it shows +5 until the animal has enough food to last
the night (more than 20). A paused person's animal gets no preview, since
nothing changes for it overnight. A chore that only unlocks later in the day has to be done
too.

"Done" means completed (approved or waiting for a grown-up), excused, or a
first-come-first-served chore a sibling got to first. A rejected try doesn't
count. Bonus and Optional chores never count, same as streaks and penalties.
On a holiday with "No penalties" on, a day with something missed is treated as
a day without chores, and the "dies tonight" countdown isn't shown.

Mood, shown on the farm:

- **Hiding** – chores were missed yesterday and today's chores that are
  available so far aren't all done. It hides in its shelter by the fence and
  won't come out to play. Catching up brings it out.
- **Sick** (health below 40) / **very sick** (below 15, lies down, too sick to
  play) – recovers only through chores.
- **Hungry** (food below 30), **bored** (joy below 30), **happy**, **content**.

By default there's no death: at 0 health it's very sick until chores bring it
back.

## Pet deaths (optional)

A parent can turn on **Animals can die if they stay sick** under Manage →
Settings → Farm pets (or `PUT /api/admin/pets` with `death_days`, or the
`set_farm_pets` MCP tool) and pick how many days, 2 to 60.

- The nightly check counts the nights in a row an animal *ends* sick (health
  below 40) **after missed chores**. It counts neglect, not slow recovery:
  - a night that ends at 40 or more resets the count;
  - a day with every chore done resets it too, even if the animal is still
    sick (and even if its food ran out, since food is bought with points), so
    doing the chores always takes the danger away;
  - a day with no chores, and a paused day, neither counts nor resets it.
- When the count reaches the setting, the animal dies that night. It is
  removed (with its accessories and pictures) and a **tombstone with its
  name** is left in the corner of the farm, on the Today screen, the farm
  sheet and the wall display. Its owner can adopt a new animal.
- A sick animal's sheet tells its owner how many more nights with missed
  chores it can take (`days_left`). Once all of today's chores are done the
  warning goes away straight away, since tonight resets the count.
- No animal dies without warning:
  - turning deaths on, or turning farm pets back on, starts every count from
    zero, and shortening the time always leaves at least one night. These
    caps are saved together with the settings in one transaction;
  - a catch-up over several days (after the server was down) never kills an
    animal; it leaves the count one short, so the owner sees "dies tonight"
    for a day first;
  - the nightly check only writes the count, or buries the animal, if
    nothing changed since it read the pet, and it re-reads the death setting
    at that moment.
- A parent can remove a tombstone in Settings (`DELETE
  /api/admin/pets/graves/{id}`, `remove_farm_grave`). Graves are never sent
  to friend families.
- A parent can **reset** an animal in Settings (`POST
  /api/admin/users/{id}/pet/reset`, `reset_farm_pet`): health, food and joy
  go back to a new pet's (80/70/70), sick nights and the missed day are
  cleared (so it comes out of hiding). Name, look, picture and items stay;
  `last_day_checked` is kept so the nightly check doesn't revisit settled
  days. No points are involved.

## Pet-care rewards

Ordinary rewards with a `pet_action`, redeemed through the normal reward
store (ledger row, stock, per-person visibility and pricing all apply):

| `pet_action` | Effect |
| --- | --- |
| `feed` | Food +40, Joy +5 |
| `treat` | Food +15, Joy +20 |
| `play` | Joy +35, Food −10 (refused while hiding or very sick) |
| `accessory` | Gives `pet_item` and puts it on (refused if already owned) |
| `restyle` | New coat colour, picked at redemption (`{"pet": {"color": …}}`) |
| `picture` | The person's own picture is shown in place of the drawn animal, sent at redemption (`{"pet": {"image": …}}`); see [custom-animals.md](custom-animals.md) |
| `character` | The animal becomes the ready-made character named by `pet_item` (dragon, gnome, hippogriff, unicorn, yeti, phoenix or griffin); refused if it already is that one. See [custom-animals.md](custom-animals.md#fantasy-characters) |
| `gift` | A treat for an animal on a linked friend family's farm, picked at redemption (`{"pet": {"friend": …}}`); see [friends.md](friends.md) |
| `playdate` | The person's animal visits a linked family's farm for the day (`{"pet": {"link": …}}`) and gains Joy +25 |
| `new_animal` | A different animal (and coat), picked at redemption (`{"pet": {"species": …, "color": …}}`). Name, health, food, joy and accessories carry over, so it's never a way out of a sick pet |

Accessories (`pet_item`) are one of 19 built-ins (hats, glasses, neckwear) or a
parent's own emoji accessory written `e:<head|face|neck>:<emoji>`, e.g. `e:head:🎓`.
Each species has four coat colours (picked free when adopting); see
`model.PetColors`. The store and farm sheet preview every pet reward on the
person's own animal, and accessories can be tried on before buying.

Refusals happen before any points move. Pet-care rewards can't be shared or
saved for, and are hidden while farm pets are off. Owned accessories can be
switched on and off for free (`PATCH /api/me/pet`). Undoing a pet-care
redemption refunds the points but leaves the effect.

## Christmas season

From five weeks before Christmas (November 20) through one week after (January 1), the farm scene dresses for winter: snow covers the field and hills, snowy pines line the far hill, the barn gets a snowy roof and strings of lights, and snow falls across the scene (it stays still when the device asks for reduced motion). The season follows the device's own date, needs no setting, and is purely visual. To preview it on any day, add `?season=christmas` to a page URL (`?season=none` forces it off, `?season=auto` returns to the calendar); the choice lasts for that browser tab. The logic lives in `web/src/pages/kid/farm/season.ts`, and the colours come from the `--farm-snow-*` / `--farm-tree*` dials in `web/src/design/themes.css`.

## API

- `GET /api/pets` – the farm: `enabled` and every animal with mood and owner.
- `GET /api/me/pet`, `POST /api/me/pet` (adopt: `name`, `species`),
  `PATCH /api/me/pet` (`name`, `accessory`).
- `GET /api/pets` also returns `death_days` (0 = off) and `graves`.
- `PUT /api/admin/pets` (`enabled`, `death_days`; either may be left out),
  `DELETE /api/admin/users/{id}/pet`, `DELETE /api/admin/pets/graves/{id}`
  (also in Settings → Farm pets).
- `POST /api/rewards/{id}/redeem` takes an optional `{"pet": {"species", "color"}}`
  for `new_animal` / `restyle` rewards. Under New a treat or play answers
  `{"pet_action", "points_spent": 0, "joy_spent"}`.
- `GET /api/pets` also returns `ruleset` (`classic` or `new`), `new_rules`
  (the New tunables, with defaults even under Classic) and `joy_accessories`
  (the accessories each accessory gift offers). Under New each animal carries
  `joy_pick_pending` and `joy_items` (its free gifts: `kind`, `item`,
  `expires_at` when it goes away).
- `PUT /api/admin/pets` takes `ruleset` and a partial `new_rules` (fields left
  out keep their values).
- `POST /api/me/pet/joy-pick` (New, while `joy_pick_pending`):
  `{"choice", "item" | "color" | "species" | "image"}` — `item` for an
  accessory or character, `color` for a coat, `species` (and optional
  `color`) for a different animal, `image` (a PNG data URL) for a picture.

Tunables live in `internal/pet/pet.go`; keep this page in step.

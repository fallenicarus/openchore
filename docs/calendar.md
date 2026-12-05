# Calendars (read-only)

Events from Google, iCloud or Outlook calendars, shown on the wallpaper wall
(next event, later today, the next six days) and on the Today screen of the
people it's switched on for.

## Adding one

1. Find the calendar's secret iCal address. In Google Calendar: Settings →
   the calendar → *Integrate calendar* → *Secret address in iCal format*.
2. Manage → Settings → Calendars: give it a name, paste the address, pick a
   colour and whose it is (a person or the whole family).

Under *Show on their own screen* choose who gets the "My calendar" card. It
starts on for parents and off for children. Parents see every calendar;
others see their own and the family's.

## Privacy and safety

- The address is a secret. It is stored in the database (so backups contain
  it), never returned by the API, logged or exported to `config.yaml`.
- The wall display needs no sign-in: anyone who can reach OpenChore can read
  event titles and times from every enabled calendar. The per-person switch
  only decides what a person's own screen shows.
- Only `https://` (or `webcal://`) addresses on the public internet are read;
  private and local addresses are refused, including after redirects.

## Refreshing

Feeds are read every 15 minutes (`CALENDAR_REFRESH_MINUTES`, at least 5), or
with *Read now*. If a feed fails, its last events stay and the screens say
the calendar may be out of date. Times use the server's `TZ`.

Repeating events, skipped and moved occurrences and all-day events are
supported. Editing events and two-way sync are not.

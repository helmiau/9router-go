### Android Home: the Active Configuration card folds behind one disclosure

The card that reports the settings a fresh install was configured with grew to
thirteen rows split across two tiers, and the split was the problem: the always
visible tier answered the question the operator came with, and the second one
hid behind a row of its own — a disclosure inside a disclosure, which asks the
operator to find two affordances to read one card.

The card now folds as a whole. Its heading is the disclosure, one tap opens or
closes every row and the Settings shortcut together, and it starts closed
because Home is the status screen: an operator who came to copy an API key
should not have to scroll past thirteen read-only rows to reach it. The fold
state is kept across repaints — the rows are rebuilt on every settings read,
and a rebuild that closed what the operator just opened would undo their only
action on the card.

Two supporting changes came with it:

**The On/Off values became pills.** A plain word in the value column reads as
another label, so a boolean state is now a rounded chip: `On` in green, `Off` in
grey, and no colour at all for a value the gateway never sent — the card states
values, it does not guess them. Both themes carry their own text colour because
the direction a colour has to move to keep its contrast flips with the
background: the light card takes `#2E7D32` (4.5:1 on white) and the night card
takes `#8BD6A0` (8.4:1 on `#1E2022`). The quota green was deliberately not
reused: `#4CAF50` measures 2.87:1 on the white card, under the floor for small
text. The outline and fill come from the theme's own success token so the chip
agrees with its text.

**No row is drawn for a field the gateway omitted.** The tenant rows printed
"Unmetered" and "No expiry" to a merchant who had never sold anything, because
a default was rendered where an absent value should have produced no row at
all. A gateway-omitted field now produces no row.

Verified on device: the card measures 140px closed and 1001px open, the API keys
card moves from `y 840` to `y 1701` with it, and a second tap closes it again.
Unit suite: 221 tests, 0 failures.

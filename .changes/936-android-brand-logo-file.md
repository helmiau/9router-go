### The app bar and drawer show the product's own icon file, not a redrawn mark

The brand tile in the app bar and the drawer header was a `FrameLayout` with a
`#FF862A` rounded-square background holding a hand-built vector of the "9r"
mark, tinted white. That drew a rounded orange square inside a rounded orange
square, and the white tint threw away the colour the artwork already carries:
the operator saw the app's silhouette doubled rather than the product's icon.

Both now draw `ic_brand_logo` directly, with no tile behind it and no tint. The
file is the product's own artwork copied from `web/public/icons/icon-512.png` -
the orange rounded square and the "9r GO" lockup are part of the file, so the
corners on screen are the file's own and nothing is drawn around them. It lives
in `res/drawable-nodpi/` because a density-scaled copy of a finished icon is
just a smaller version of the same file; `fitCenter` sizes it to the 32dp app
bar slot and the 40dp drawer slot.

`ic_logo_mark.xml` and `bg_tile_primary.xml` were deleted with their last two
callers: keeping a redrawn mark and an extra tile around invites the next screen
to use them and reintroduce the doubled square. The stale reference to
`bg_tile_primary` in `bg_skill_icon.xml`'s comment was removed too.

Verified on device: the app bar and the open drawer both show the icon file's
orange rounded square with the wordmark, at the same size as before.

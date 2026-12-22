BEGIN;

-- A link is held when an admin switched it off while someone else owned it.
-- Only an admin can switch a held link on again. Existing links start without
-- a hold, and redirects read none of these columns.
ALTER TABLE links
    -- When the hold began. Set means held, also after the admin was removed.
    ADD COLUMN held_at     timestamptz,
    -- The admin who held the link; null once that admin is removed.
    ADD COLUMN held_by     bigint REFERENCES users (id) ON DELETE SET NULL,
    -- Shown to the owner. Empty when none was given; never in the audit log.
    ADD COLUMN held_reason text NOT NULL DEFAULT '' CHECK (char_length(held_reason) <= 200),
    ADD CONSTRAINT links_held_only_when_off CHECK (held_at IS NULL OR disabled_at IS NOT NULL),
    ADD CONSTRAINT links_hold_details_only_when_held
        CHECK (held_at IS NOT NULL OR (held_by IS NULL AND held_reason = ''));

COMMIT;

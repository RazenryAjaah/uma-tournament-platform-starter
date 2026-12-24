-- Migration 000008: Expand tournament_announcements.body length limit to support rich WYSIWYG HTML formatting.
-- Additive and immutable migration preserving all existing rows.

ALTER TABLE tournament_announcements
    DROP CONSTRAINT IF EXISTS announcements_body_len_chk;

ALTER TABLE tournament_announcements
    ADD CONSTRAINT announcements_body_len_chk CHECK (LENGTH(BTRIM(body)) BETWEEN 2 AND 16000);

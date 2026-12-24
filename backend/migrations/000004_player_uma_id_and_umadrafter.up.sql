-- Migration 000004: Player Uma Trainer ID (id_uma) & UmaDrafter Draft Schema (Umapyoi-backed)
-- Additive and immutable migration preserving all existing data.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS uma_id TEXT NOT NULL DEFAULT '';

ALTER TABLE registrations
    ADD COLUMN IF NOT EXISTS uma_id TEXT NOT NULL DEFAULT '';

ALTER TABLE participants
    ADD COLUMN IF NOT EXISTS uma_id TEXT NOT NULL DEFAULT '';

ALTER TABLE draft_sessions
    ADD COLUMN IF NOT EXISTS format_style TEXT NOT NULL DEFAULT 'umadrafter'
        CHECK (format_style IN ('standard', 'umadrafter')),
    ADD COLUMN IF NOT EXISTS current_phase TEXT NOT NULL DEFAULT 'pre_ban'
        CHECK (current_phase IN ('pre_ban', 'snake_pick', 'post_ban', 'completed')),
    ADD COLUMN IF NOT EXISTS pre_bans_per_player INT NOT NULL DEFAULT 1
        CHECK (pre_bans_per_player BETWEEN 0 AND 10),
    ADD COLUMN IF NOT EXISTS picks_per_player INT NOT NULL DEFAULT 3
        CHECK (picks_per_player BETWEEN 1 AND 15),
    ADD COLUMN IF NOT EXISTS post_bans_per_player INT NOT NULL DEFAULT 1
        CHECK (post_bans_per_player BETWEEN 0 AND 10),
    ADD COLUMN IF NOT EXISTS turn_order JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE draft_picks
    ADD COLUMN IF NOT EXISTS action_type TEXT NOT NULL DEFAULT 'pick'
        CHECK (action_type IN ('pre_ban', 'pick', 'post_ban')),
    ADD COLUMN IF NOT EXISTS target_participant_id UUID REFERENCES participants(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS umapyoi_chara_id INT,
    ADD COLUMN IF NOT EXISTS uma_game_id INT,
    ADD COLUMN IF NOT EXISTS uma_name_en TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS uma_name_jp TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS uma_thumb_img TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS uma_color_main TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS draft_picks_session_action_idx
    ON draft_picks (draft_session_id, action_type, pick_number ASC);

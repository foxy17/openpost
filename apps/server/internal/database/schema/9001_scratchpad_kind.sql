-- Fork migration. This fork numbers its own files from 9001, so a new upstream
-- number never collides. Existing ideas are notes; a workflow can save videos.
ALTER TABLE scratchpad_items
    ADD COLUMN kind text NOT NULL DEFAULT 'note' CHECK (kind IN ('note', 'video'));

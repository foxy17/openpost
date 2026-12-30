-- Fork migration. A workflow can delete the ideas it saved after some days.
-- Ideas people write have no workflow and never get a date.
ALTER TABLE scratchpad_items
    ADD COLUMN workflow_id text REFERENCES workflows (id) ON DELETE SET NULL,
    ADD COLUMN workflow_step_id text NOT NULL DEFAULT '',
    ADD COLUMN delete_at timestamp without time zone;
CREATE INDEX scratchpad_workflow_idx ON scratchpad_items (workflow_id, workflow_step_id) WHERE workflow_id IS NOT NULL;
CREATE INDEX scratchpad_delete_idx ON scratchpad_items (delete_at) WHERE delete_at IS NOT NULL;

-- Name the workflow of ideas saved before this, from the run that saved them.
-- This only records where they came from. It deletes nothing.
UPDATE scratchpad_items AS i
SET workflow_id = saved.workflow_id, workflow_step_id = saved.step_id
FROM (
    SELECT r.workflow_id, r.workspace_id, step ->> 'step_id' AS step_id, step -> 'output' ->> 'id' AS idea_id
    FROM workflow_runs AS r
    CROSS JOIN LATERAL jsonb_array_elements(
        CASE jsonb_typeof(r.results_json) WHEN 'array' THEN r.results_json ELSE '[]'::jsonb END
    ) AS step
    WHERE step ->> 'kind' = 'save_idea'
) AS saved
WHERE i.id = saved.idea_id AND i.workspace_id = saved.workspace_id;

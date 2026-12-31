CREATE INDEX CONCURRENTLY IF NOT EXISTS issue_label_workspace_type_idx
    ON issue_label (workspace_id, resource_type);

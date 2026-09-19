UPDATE account_auto_delete_policy
SET enabled = TRUE, updated_at = NOW()
WHERE id = 1;

DROP INDEX IF EXISTS messaging_threads_one_active_direct_conversation;
ALTER TABLE messaging_threads DROP COLUMN IF EXISTS direct_key;

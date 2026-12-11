-- Profile photo for user_profiles. Stored as a data URL (base64) produced by
-- the client after downscaling to ~256px, so no object storage is needed.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS avatar TEXT;

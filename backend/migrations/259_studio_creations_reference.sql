-- Creation Center history: record which image was used as the first frame
-- for an image-to-video generation, so history can show it and "reuse
-- parameters" can re-attach it. Uploaded first frames are sent to upstream
-- as data URLs and are not stored, so reference_r2_key stays empty until a
-- stored-upload path exists; reference_image_url is set for picked images.
ALTER TABLE studio_creations ADD COLUMN IF NOT EXISTS reference_image_url TEXT;
ALTER TABLE studio_creations ADD COLUMN IF NOT EXISTS reference_r2_key TEXT;

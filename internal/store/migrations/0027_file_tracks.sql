-- The tracks of what the library holds, read in the files themselves: the
-- subtitle languages, and whether the languages of the file are its real
-- audio tracks (1) or what its release name states (0). A profile may want
-- subtitles apart from the audio (EF-11).
ALTER TABLE media_files ADD COLUMN subtitle_languages TEXT NOT NULL DEFAULT '';
ALTER TABLE media_files ADD COLUMN tracks_probed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE quality_profiles ADD COLUMN subtitle_languages TEXT NOT NULL DEFAULT '';

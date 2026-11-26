-- The summaries kept in memory follow the library media by media (ADR 0049).
--
-- Every change of what the summaries read still moves the revision of the
-- library, and it now also records, in library_changes, the media it was
-- about, under the revision it brought: the summaries are then read again
-- for the media changed since the revision they were read at, not for the
-- whole library. A change of the quality profiles is recorded under media 0:
-- every media is read again.
--
-- An update moves nothing when it leaves alone what the summaries read: the
-- tracks a probe reads (media_info), the time of a refresh, the monitoring
-- of an episode, a title written again as it was.
--
-- A change is recorded by a DELETE then an INSERT, never by INSERT OR
-- REPLACE: a statement with ON CONFLICT that fires a trigger imposes its
-- own conflict handling on the statements of the trigger.

CREATE TABLE library_changes (
    media_id INTEGER PRIMARY KEY,
    revision INTEGER NOT NULL
) STRICT;

CREATE INDEX library_changes_revision ON library_changes (revision);

DROP TRIGGER media_insert_moves_library_revision;
DROP TRIGGER media_update_moves_library_revision;
DROP TRIGGER media_delete_moves_library_revision;
DROP TRIGGER units_insert_moves_library_revision;
DROP TRIGGER units_update_moves_library_revision;
DROP TRIGGER units_delete_moves_library_revision;
DROP TRIGGER versions_insert_moves_library_revision;
DROP TRIGGER versions_update_moves_library_revision;
DROP TRIGGER versions_delete_moves_library_revision;
DROP TRIGGER media_files_insert_moves_library_revision;
DROP TRIGGER media_files_update_moves_library_revision;
DROP TRIGGER media_files_delete_moves_library_revision;
DROP TRIGGER quality_profiles_insert_moves_library_revision;
DROP TRIGGER quality_profiles_update_moves_library_revision;
DROP TRIGGER quality_profiles_delete_moves_library_revision;
DROP TRIGGER quality_profile_qualities_insert_moves_library_revision;
DROP TRIGGER quality_profile_qualities_update_moves_library_revision;
DROP TRIGGER quality_profile_qualities_delete_moves_library_revision;
DROP TRIGGER quality_profile_defaults_insert_moves_library_revision;
DROP TRIGGER quality_profile_defaults_update_moves_library_revision;
DROP TRIGGER quality_profile_defaults_delete_moves_library_revision;

-- media: what ListMediaSummaryRows reads.

CREATE TRIGGER media_insert_moves_library_revision AFTER INSERT ON media
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = NEW.id;
    INSERT INTO library_changes (media_id, revision) SELECT NEW.id, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER media_update_moves_library_revision AFTER UPDATE ON media
WHEN OLD.id IS NOT NEW.id OR OLD.kind IS NOT NEW.kind OR OLD.title IS NOT NEW.title
  OR OLD.original_title IS NOT NEW.original_title OR OLD.year IS NOT NEW.year
  OR OLD.original_language IS NOT NEW.original_language OR OLD.runtime_minutes IS NOT NEW.runtime_minutes
  OR OLD.monitored IS NOT NEW.monitored OR OLD.added_at IS NOT NEW.added_at
  OR OLD.tmdb_id IS NOT NEW.tmdb_id OR OLD.tvdb_id IS NOT NEW.tvdb_id OR OLD.imdb_id IS NOT NEW.imdb_id
  OR OLD.overview IS NOT NEW.overview OR OLD.poster_path IS NOT NEW.poster_path
  OR OLD.series_status IS NOT NEW.series_status
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = OLD.id;
    INSERT INTO library_changes (media_id, revision) SELECT OLD.id, revision FROM library_revision WHERE id = 1;
    DELETE FROM library_changes WHERE media_id = NEW.id;
    INSERT INTO library_changes (media_id, revision) SELECT NEW.id, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER media_delete_moves_library_revision AFTER DELETE ON media
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = OLD.id;
    INSERT INTO library_changes (media_id, revision) SELECT OLD.id, revision FROM library_revision WHERE id = 1;
END;

-- units: what ListUnitSummaryRows reads.

CREATE TRIGGER units_insert_moves_library_revision AFTER INSERT ON units
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = NEW.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT NEW.media_id, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER units_update_moves_library_revision AFTER UPDATE ON units
WHEN OLD.id IS NOT NEW.id OR OLD.media_id IS NOT NEW.media_id OR OLD.kind IS NOT NEW.kind
  OR OLD.season_number IS NOT NEW.season_number OR OLD.release_date IS NOT NEW.release_date
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = OLD.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT OLD.media_id, revision FROM library_revision WHERE id = 1;
    DELETE FROM library_changes WHERE media_id = NEW.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT NEW.media_id, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER units_delete_moves_library_revision AFTER DELETE ON units
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = OLD.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT OLD.media_id, revision FROM library_revision WHERE id = 1;
END;

-- versions: what ListVersionSummaryRows reads.

CREATE TRIGGER versions_insert_moves_library_revision AFTER INSERT ON versions
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = NEW.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT NEW.media_id, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER versions_update_moves_library_revision AFTER UPDATE ON versions
WHEN OLD.id IS NOT NEW.id OR OLD.media_id IS NOT NEW.media_id OR OLD.name IS NOT NEW.name
  OR OLD.root_folder_id IS NOT NEW.root_folder_id OR OLD.quality_profile_id IS NOT NEW.quality_profile_id
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = OLD.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT OLD.media_id, revision FROM library_revision WHERE id = 1;
    DELETE FROM library_changes WHERE media_id = NEW.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT NEW.media_id, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER versions_delete_moves_library_revision AFTER DELETE ON versions
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = OLD.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT OLD.media_id, revision FROM library_revision WHERE id = 1;
END;

-- media_files: what ListUnitSummaryRows, ListFileSummaryRows and
-- ListFileLanguageRows read.

CREATE TRIGGER media_files_insert_moves_library_revision AFTER INSERT ON media_files
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = NEW.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT NEW.media_id, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER media_files_update_moves_library_revision AFTER UPDATE ON media_files
WHEN OLD.media_id IS NOT NEW.media_id OR OLD.version_id IS NOT NEW.version_id OR OLD.unit_id IS NOT NEW.unit_id
  OR OLD.quality IS NOT NEW.quality OR OLD.path IS NOT NEW.path OR OLD.size IS NOT NEW.size
  OR OLD.languages IS NOT NEW.languages
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = OLD.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT OLD.media_id, revision FROM library_revision WHERE id = 1;
    DELETE FROM library_changes WHERE media_id = NEW.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT NEW.media_id, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER media_files_delete_moves_library_revision AFTER DELETE ON media_files
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = OLD.media_id;
    INSERT INTO library_changes (media_id, revision) SELECT OLD.media_id, revision FROM library_revision WHERE id = 1;
END;

-- The quality profiles: every summary is weighed against them again.

CREATE TRIGGER quality_profiles_insert_moves_library_revision AFTER INSERT ON quality_profiles
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER quality_profiles_update_moves_library_revision AFTER UPDATE ON quality_profiles
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER quality_profiles_delete_moves_library_revision AFTER DELETE ON quality_profiles
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER quality_profile_qualities_insert_moves_library_revision AFTER INSERT ON quality_profile_qualities
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER quality_profile_qualities_update_moves_library_revision AFTER UPDATE ON quality_profile_qualities
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER quality_profile_qualities_delete_moves_library_revision AFTER DELETE ON quality_profile_qualities
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER quality_profile_defaults_insert_moves_library_revision AFTER INSERT ON quality_profile_defaults
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER quality_profile_defaults_update_moves_library_revision AFTER UPDATE ON quality_profile_defaults
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

CREATE TRIGGER quality_profile_defaults_delete_moves_library_revision AFTER DELETE ON quality_profile_defaults
BEGIN
    UPDATE library_revision SET revision = revision + 1;
    DELETE FROM library_changes WHERE media_id = 0;
    INSERT INTO library_changes (media_id, revision) SELECT 0, revision FROM library_revision WHERE id = 1;
END;

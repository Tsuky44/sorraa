-- The revision of the library (NF-01, ADR 0044): a number that moves with
-- every change of what the summaries of the library are read from, so that
-- they can be kept in memory until it moves. Triggers move it whatever
-- writes. A migration that rebuilds one of these tables creates its
-- triggers again.

CREATE TABLE library_revision (
    id       INTEGER PRIMARY KEY CHECK (id = 1),
    revision INTEGER NOT NULL
) STRICT;

INSERT INTO library_revision (id, revision) VALUES (1, 0);

CREATE TRIGGER media_insert_moves_library_revision AFTER INSERT ON media
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER media_update_moves_library_revision AFTER UPDATE ON media
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER media_delete_moves_library_revision AFTER DELETE ON media
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;

CREATE TRIGGER units_insert_moves_library_revision AFTER INSERT ON units
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER units_update_moves_library_revision AFTER UPDATE ON units
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER units_delete_moves_library_revision AFTER DELETE ON units
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;

CREATE TRIGGER versions_insert_moves_library_revision AFTER INSERT ON versions
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER versions_update_moves_library_revision AFTER UPDATE ON versions
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER versions_delete_moves_library_revision AFTER DELETE ON versions
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;

CREATE TRIGGER media_files_insert_moves_library_revision AFTER INSERT ON media_files
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER media_files_update_moves_library_revision AFTER UPDATE ON media_files
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER media_files_delete_moves_library_revision AFTER DELETE ON media_files
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;

CREATE TRIGGER quality_profiles_insert_moves_library_revision AFTER INSERT ON quality_profiles
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER quality_profiles_update_moves_library_revision AFTER UPDATE ON quality_profiles
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER quality_profiles_delete_moves_library_revision AFTER DELETE ON quality_profiles
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;

CREATE TRIGGER quality_profile_qualities_insert_moves_library_revision AFTER INSERT ON quality_profile_qualities
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER quality_profile_qualities_update_moves_library_revision AFTER UPDATE ON quality_profile_qualities
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER quality_profile_qualities_delete_moves_library_revision AFTER DELETE ON quality_profile_qualities
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;

CREATE TRIGGER quality_profile_defaults_insert_moves_library_revision AFTER INSERT ON quality_profile_defaults
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER quality_profile_defaults_update_moves_library_revision AFTER UPDATE ON quality_profile_defaults
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;
CREATE TRIGGER quality_profile_defaults_delete_moves_library_revision AFTER DELETE ON quality_profile_defaults
BEGIN
    UPDATE library_revision SET revision = revision + 1;
END;

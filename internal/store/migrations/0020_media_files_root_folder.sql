-- Telling the folders of a root folder the library already holds files in
-- (EF-32), and counting the units a file is held for, read the files by
-- where they are.
CREATE INDEX media_files_root_folder_id_path ON media_files (root_folder_id, path);

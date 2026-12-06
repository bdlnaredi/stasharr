-- when each item was last filled in from ThePornDB and StashDB
CREATE TABLE `metadata_sync_state` (
  `kind` varchar(32) not null,
  `item_id` integer not null,
  `synced_at` datetime not null,
  PRIMARY KEY (`kind`, `item_id`)
);

-- performers, studios or tags that look like the same one (both linked to
-- the same ThePornDB or StashDB entry), for review
CREATE TABLE `metadata_duplicates` (
  `id` integer not null primary key autoincrement,
  `kind` varchar(16) not null,
  `keep_id` integer not null,
  `other_id` integer not null,
  `endpoint` varchar(255) not null,
  `stash_id` varchar(255) not null,
  `status` varchar(16) not null,
  `created_at` datetime not null
);
CREATE UNIQUE INDEX `metadata_duplicates_pair` ON `metadata_duplicates` (`kind`, `keep_id`, `other_id`);
CREATE INDEX `metadata_duplicates_status` ON `metadata_duplicates` (`status`, `created_at`);

-- markers brought in from ThePornDB, so they are not added twice
CREATE TABLE `tpdb_marker_imports` (
  `scene_id` integer not null,
  `marker_key` varchar(255) not null,
  PRIMARY KEY (`scene_id`, `marker_key`),
  foreign key(`scene_id`) references `scenes`(`id`) on delete CASCADE
);

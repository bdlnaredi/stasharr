-- Stasharr: TV channels, endless lean-back channels of scenes or marker
-- moments chosen by tags, performers, studios and movies.
CREATE TABLE `tv_channels` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `name` TEXT NOT NULL,
  `kind` TEXT NOT NULL DEFAULT 'scenes',
  `tag_ids` TEXT NOT NULL DEFAULT '[]',
  `performer_ids` TEXT NOT NULL DEFAULT '[]',
  `studio_ids` TEXT NOT NULL DEFAULT '[]',
  `group_ids` TEXT NOT NULL DEFAULT '[]',
  `clip_seconds` INTEGER NOT NULL DEFAULT 45,
  `position` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL
);

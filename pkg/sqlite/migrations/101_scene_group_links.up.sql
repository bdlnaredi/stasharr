-- how many times a scene's movie was looked up without finding one
ALTER TABLE `scene_group_checks` ADD COLUMN `attempts` integer not null default 1;

-- movies linked automatically, suggested for review, or rejected
CREATE TABLE `scene_group_links` (
  `id` integer not null primary key autoincrement,
  `scene_id` integer not null,
  `group_id` integer,
  `group_name` varchar(255) not null,
  `name_key` varchar(255) not null,
  `scene_index` integer,
  `source` varchar(255) not null,
  `reason` text not null default '',
  `status` varchar(16) not null,
  `created_group` boolean not null default 0,
  `data` text,
  `created_at` datetime not null,
  foreign key(`scene_id`) references `scenes`(`id`) on delete CASCADE,
  foreign key(`group_id`) references `groups`(`id`) on delete SET NULL
);
CREATE UNIQUE INDEX `scene_group_links_scene_name` ON `scene_group_links` (`scene_id`, `name_key`);
CREATE INDEX `scene_group_links_status` ON `scene_group_links` (`status`, `created_at`);

-- Movies Stasharr added from a name alone (no link, cover, studio or date)
-- since 4 December 2026 go on the list of automatic links, so they can be
-- checked and undone.
INSERT INTO `scene_group_links` (`scene_id`, `group_id`, `group_name`, `name_key`, `scene_index`, `source`, `reason`, `status`, `created_group`, `created_at`)
SELECT gs.`scene_id`, g.`id`, g.`name`, lower(g.`name`), gs.`scene_index`, 'name only',
  'Added from a title, file or folder name alone, before suggestions existed: check it.', 'linked', 1, g.`created_at`
FROM `groups` g
JOIN `groups_scenes` gs ON gs.`group_id` = g.`id`
WHERE g.`created_at` >= '2026-12-04'
  AND g.`front_image_blob` IS NULL
  AND g.`studio_id` IS NULL
  AND g.`date` IS NULL
  AND NOT EXISTS (SELECT 1 FROM `group_urls` u WHERE u.`group_id` = g.`id`);

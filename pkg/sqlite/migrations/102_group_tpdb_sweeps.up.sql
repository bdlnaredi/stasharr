-- when a ThePornDB movie's scene listing was last read, to link the scenes
-- ThePornDB adds to it later
CREATE TABLE `group_tpdb_sweeps` (
  `group_id` integer not null primary key,
  `swept_at` datetime not null,
  foreign key(`group_id`) references `groups`(`id`) on delete CASCADE
);

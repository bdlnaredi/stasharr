-- Stasharr: when each scene was last checked for the movie (group) it is
-- part of, so scenes without one are looked up again later, but not on
-- every run.
CREATE TABLE `scene_group_checks` (
  `scene_id` integer not null primary key,
  `checked_at` datetime not null,
  `found` boolean not null default 0,
  foreign key(`scene_id`) references `scenes`(`id`) on delete CASCADE
);

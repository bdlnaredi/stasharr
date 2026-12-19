-- Stasharr: a scene can be one part of a longer file (a compilation or a
-- full movie): where in the file it starts and ends, in seconds.
ALTER TABLE `scenes` ADD COLUMN `part_start` REAL;
ALTER TABLE `scenes` ADD COLUMN `part_end` REAL;

ALTER TABLE employees RENAME COLUMN telegram_url TO telegram_username;
ALTER TABLE employees RENAME COLUMN mattermost_url TO mattermost_username;

UPDATE employees
SET telegram_username = ''
WHERE telegram_username IS NOT NULL
AND (
	telegram_username LIKE 'https://t.me/%'
	OR telegram_username LIKE 'tg://%'
);

UPDATE employees
SET telegram_username = replace(
	replace(telegram_username, 'https://t.me/', ''),
	'tg://',
	''
);

UPDATE employees
SET telegram_username = replace(telegram_username, '@', '');

UPDATE employees
SET mattermost_username = ''
WHERE mattermost_username IS NOT NULL
AND mattermost_username NOT LIKE 'https://%';

UPDATE employees
SET mattermost_username = replace(
	replace(
		replace(mattermost_username, 'https://', ''),
		'/@',
		'/'
	),
	'@',
	''
);

UPDATE employees
SET mattermost_username = ''
WHERE mattermost_username LIKE '%/%';

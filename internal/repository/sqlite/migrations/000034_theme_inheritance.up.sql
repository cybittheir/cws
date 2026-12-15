-- Older releases used the removed 'mist' and 'sage' themes. A user theme that
-- is not one of the current themes now means "use the company theme"; the
-- company itself always needs a valid theme, so fall back to light.
UPDATE users
SET theme = ''
WHERE theme NOT IN ('light', 'dark', 'mono', 'cyan', 'olive', 'peach');

UPDATE companies
SET default_theme = CASE default_theme
    WHEN 'mist' THEN 'light'
    WHEN 'sage' THEN 'olive'
    ELSE 'light'
END
WHERE default_theme NOT IN ('light', 'dark', 'mono', 'cyan', 'olive', 'peach');

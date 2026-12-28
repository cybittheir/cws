package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"corporate-workspace/internal/domain"

	"golang.org/x/crypto/bcrypt"
)

func (s *Store) Authenticate(ctx context.Context, email, password string) (domain.User, error) {
	var userID int
	var passwordHash string

	err := s.db.QueryRowContext(ctx, `
SELECT id, password_hash
FROM users
WHERE lower(email) = lower(?) AND status = 'active'
`, strings.TrimSpace(email)).Scan(&userID, &passwordHash)
	if err != nil {
		return domain.User{}, errors.New("invalid credentials")
	}

	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
		return domain.User{}, errors.New("invalid credentials")
	}

	return s.user(ctx, userID)
}

func (s *Store) UserByID(ctx context.Context, userID int) (domain.User, error) {
	return s.user(ctx, userID)
}

func (s *Store) UserAvatar(ctx context.Context, userID int) (string, error) {
	var image string
	err := s.db.QueryRowContext(ctx, `
SELECT coalesce(avatar_image, '')
FROM users
WHERE id = ?
`, userID).Scan(&image)

	return image, err
}

func (s *Store) UpdateUserAvatar(ctx context.Context, userID int, avatarImage string) error {
	result, err := s.db.ExecContext(ctx, `
UPDATE users SET avatar_image = ? WHERE id = ?
`, strings.TrimSpace(avatarImage), userID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return errors.New("user not found")
	}

	return nil
}

func (s *Store) user(ctx context.Context, userID int) (domain.User, error) {
	var user domain.User
	var dutyDepartmentIDs string

	err := s.db.QueryRowContext(ctx, `
SELECT
	id,
	email,
	password_hash,
	full_name,
	theme,
	avatar_image,
	first_name,
	last_name,
	middle_name,
	city,
	mobile_phone,
	personal_email,
	telegram_username,
	telegram_chat_id,
	coalesce(birthday, '') AS birthday,
	show_birthday,
	calendar_digest_birthdays,
	calendar_digest_holidays,
	calendar_digest_vacations,
	calendar_digest_email,
	calendar_digest_telegram,
	calendar_digest_mattermost,
	telegram_registered_at,
	calendar_hidden_layers,
	sidebar_widgets_enabled,
	duty_department_filter_set,
	duty_department_ids,
	duty_notify_day_before,
	duty_notify_hour_before,
	duty_notify_department_daily
FROM users
WHERE id = ? AND status = 'active'
`, userID).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.Name,
		&user.Theme,
		&user.AvatarImage,
		&user.FirstName,
		&user.LastName,
		&user.MiddleName,
		&user.City,
		&user.MobilePhone,
		&user.PersonalEmail,
		&user.TelegramUsername,
		&user.TelegramChatID,
		&user.Birthday,
		&user.ShowBirthday,
		&user.CalendarDigestBirthdays,
		&user.CalendarDigestHolidays,
		&user.CalendarDigestVacations,
		&user.CalendarDigestEmail,
		&user.CalendarDigestTelegram,
		&user.CalendarDigestMattermost,
		&user.TelegramRegisteredAt,
		&user.CalendarHiddenLayers,
		&user.SidebarWidgetsEnabled,
		&user.DutyDepartmentFilterSet,
		&dutyDepartmentIDs,
		&user.DutyNotifyDayBefore,
		&user.DutyNotifyHourBefore,
		&user.DutyNotifyDepartmentDaily,
	)
	if err != nil {
		return domain.User{}, err
	}
	user.DutyDepartmentIDs = domain.ParseDutyDepartmentIDs(dutyDepartmentIDs)

	rows, err := s.db.QueryContext(ctx, `
SELECT m.company_id, c.name, m.role, m.status
FROM company_memberships AS m
JOIN companies AS c ON c.id = m.company_id
WHERE m.user_id = ?
ORDER BY m.company_id
`, userID)
	if err != nil {
		return domain.User{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var membership domain.Membership
		var status string

		if err := rows.Scan(
			&membership.CompanyID,
			&membership.CompanyName,
			&membership.Role,
			&status,
		); err != nil {
			return domain.User{}, err
		}

		membership.Active = status == "active"
		user.Memberships = append(user.Memberships, membership)
	}

	return user, rows.Err()
}

func (s *Store) SearchUsers(
	ctx context.Context,
	query string,
	limit int,
) ([]domain.UserSearchResult, error) {
	query = strings.TrimSpace(query)

	if limit <= 0 {
		limit = 10
	}

	if limit > 50 {
		limit = 50
	}

	search := strings.ToLower(query)

	rows, err := s.db.QueryContext(ctx, `
SELECT
	u.id,
	u.email,
	u.full_name,
	m.company_id,
	c.name,
	m.role,
	m.status
FROM users u
LEFT JOIN company_memberships m ON m.user_id = u.id
LEFT JOIN companies c ON c.id = m.company_id
ORDER BY u.id
LIMIT 500
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := make(map[int]*domain.UserSearchResult)
	var order []int

	for rows.Next() {
		var (
			userID    int
			email     string
			name      string
			companyID sql.NullInt64
			company   sql.NullString
			role      sql.NullString
			status    sql.NullString
		)

		if err := rows.Scan(
			&userID,
			&email,
			&name,
			&companyID,
			&company,
			&role,
			&status,
		); err != nil {
			return nil, err
		}

		result, ok := byID[userID]
		if !ok {
			result = &domain.UserSearchResult{
				ID:    userID,
				Email: email,
				Name:  name,
			}

			parts := strings.Fields(name)
			if len(parts) > 0 {
				result.FirstName = parts[0]
			}
			if len(parts) > 1 {
				result.LastName = parts[len(parts)-1]
			}
			if len(parts) > 2 {
				result.MiddleName = strings.Join(parts[1:len(parts)-1], " ")
			}

			byID[userID] = result
			order = append(order, userID)
		}

		if companyID.Valid && role.Valid && status.Valid {
			result.Memberships = append(result.Memberships, domain.Membership{
				CompanyID:   int(companyID.Int64),
				CompanyName: company.String,
				Role:        domain.Role(role.String),
				Active:      status.String == "active",
			})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	workEmails, err := s.userWorkEmails(ctx)
	if err != nil {
		return nil, err
	}

	var results []domain.UserSearchResult

	for _, id := range order {
		result := byID[id]

		matched :=
			strings.Contains(strings.ToLower(result.Email), search) ||
				strings.Contains(strings.ToLower(result.Name), search)

		if !matched {
			for workEmail := range workEmails[id] {
				if strings.Contains(strings.ToLower(workEmail), search) {
					matched = true
					break
				}
			}
		}

		if matched {
			results = append(results, *result)
		}
	}

	sort.Slice(results, func(i, j int) bool {
		left := strings.EqualFold(results[i].Email, query)
		right := strings.EqualFold(results[j].Email, query)

		if left != right {
			return left
		}

		if results[i].Name != results[j].Name {
			return results[i].Name < results[j].Name
		}

		return results[i].Email < results[j].Email
	})

	if len(results) > limit {
		results = results[:limit]
	}

	return results, nil
}

func (s *Store) userWorkEmails(ctx context.Context) (map[int]map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT user_id, work_email
FROM employees
WHERE user_id IS NOT NULL
AND work_email <> ''
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int]map[string]bool)

	for rows.Next() {
		var userID int
		var workEmail string

		if err := rows.Scan(&userID, &workEmail); err != nil {
			return nil, err
		}

		if result[userID] == nil {
			result[userID] = make(map[string]bool)
		}

		result[userID][workEmail] = true
	}

	return result, rows.Err()
}

func (s *Store) UpdateUserSettings(
	ctx context.Context,
	userID int,
	theme string,
	digestBirthdays, digestHolidays, digestVacations bool,
	digestEmail, digestTelegram, digestMattermost bool,
	sidebarWidgetsEnabled bool,
	dutyNotifyDayBefore, dutyNotifyHourBefore, dutyNotifyDepartmentDaily bool,
) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE users SET theme = ?,
	calendar_digest_birthdays = ?,
	calendar_digest_holidays = ?,
	calendar_digest_vacations = ?,
	calendar_digest_email = ?,
	calendar_digest_telegram = ?,
	calendar_digest_mattermost = ?,
	sidebar_widgets_enabled = ?,
	duty_notify_day_before = ?,
	duty_notify_hour_before = ?,
	duty_notify_department_daily = ?
WHERE id = ?
`, theme, digestBirthdays, digestHolidays, digestVacations,
		digestEmail, digestTelegram, digestMattermost, sidebarWidgetsEnabled,
		dutyNotifyDayBefore, dutyNotifyHourBefore, dutyNotifyDepartmentDaily, userID)

	return err
}

// UpdateUserCalendarLayers stores the comma-separated list of hidden layers.
func (s *Store) UpdateUserCalendarLayers(
	ctx context.Context,
	userID int,
	hiddenLayers string,
) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE users SET calendar_hidden_layers = ?
WHERE id = ?
`, hiddenLayers, userID)

	return err
}

// UpdateUserDutyDepartments stores the explicit department choice of the
// calendar duty filter. An empty list is stored as an explicit "show none"
// choice and differs from the default own-department selection.
func (s *Store) UpdateUserDutyDepartments(
	ctx context.Context,
	userID int,
	departmentIDs []int,
) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE users SET duty_department_filter_set = 1,
    duty_department_ids = ?
WHERE id = ?
`, domain.JoinDutyDepartmentIDs(departmentIDs), userID)

	return err
}

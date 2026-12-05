package sqlite

import (
	"context"

	"golang.org/x/crypto/bcrypt"
)

func (s *Store) seed(ctx context.Context) error {
	var count int

	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
		return err
	}

	if count > 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
INSERT INTO companies (id, name, logo_text, time_zone, default_theme) VALUES
(1, 'ООО «Альфа»', 'A', 'Asia/Vladivostok', 'mist'),
(2, 'ООО «Бета»', 'B', 'Asia/Vladivostok', 'sage');

INSERT INTO departments (id, company_id, parent_id, name, sort_order) VALUES
(4, 1, NULL, 'Дирекция', 1),
(5, 1, NULL, 'Коммерческий блок', 2),
(6, 2, NULL, 'Технологии', 1);

INSERT INTO departments (id, company_id, parent_id, name, sort_order) VALUES
(1, 1, 4, 'ИТ-служба', 1),
(2, 1, 5, 'Отдел продаж', 1),
(3, 2, 6, 'Разработка', 1);
`)
	if err != nil {
		return err
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("demo"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO users (
	id, email, password_hash, full_name, theme, status,
	first_name, last_name, middle_name, city, mobile_phone,
	personal_email, telegram_username
)
VALUES
	(1, ?, ?, 'Анна Петрова', 'mist', 'active', 'Анна', 'Петрова', '', 'Владивосток', '+7 900 000-00-01', '', ''),
	(2, ?, ?, 'Иван Петров', 'sage', 'active', 'Иван', 'Петров', 'Алексеевич', 'Владивосток', '+7 900 000-00-02', '', '');
`,
		"admin@alpha.example", string(passwordHash),
		"ivan@alpha.example", string(passwordHash),
	)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO positions (id, company_id, name) VALUES
(1, 1, 'HR-менеджер'),
(2, 1, 'Senior Go-разработчик'),
(3, 1, 'Аналитик'),
(4, 1, 'Руководитель отдела продаж'),
(5, 1, 'Менеджер по продажам');

INSERT INTO company_memberships (user_id, company_id, role, status) VALUES
(1, 1, 'company_admin', 'active'),
(1, 2, 'department_manager', 'active'),
(2, 1, 'employee', 'active');

INSERT INTO employees (
        id, user_id, company_id, position_id, internal_phone, work_email,
        mattermost_username, primary_department_id, role, status,
        date_hired, version
) VALUES
        (1, 1, 1, 1, '101', 'admin@alpha.example', '', 1, 'company_admin', 'active', '2021-03-01', 1),
        (2, 2, 1, 2, '205', 'ivan@alpha.example', '', 1, 'employee', 'active', '2021-03-01', 1),
        (3, NULL, 1, 3, '206', 'm.sokolova@alpha.example', '', 1, 'employee', 'active', '2021-03-01', 1),
        (4, NULL, 1, 4, '311', 'o.volkova@alpha.example', '', 2, 'department_manager', 'active', '2021-03-01', 1),
        (5, NULL, 1, 5, '312', 's.kim@alpha.example', '', 2, 'employee', 'active', '2021-03-01', 1);
`)

	if err != nil {
		return err
	}

	return tx.Commit()
}

package domain

type SuperAdmin struct {
	ID       int
	Username string
}

type SuperAdminSession struct {
	Admin     SuperAdmin
	CSRFToken string
}

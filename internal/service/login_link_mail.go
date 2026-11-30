package service

import (
	"fmt"
	"html"
	"strings"
	"time"

	"corporate-workspace/internal/mailer"
)

func buildLoginLinkMessage(
	email, fullName, companyName, link, timeZone string,
	expiresAt time.Time,
) mailer.Message {
	location, err := time.LoadLocation(timeZone)
	if err != nil {
		location = time.UTC
	}

	expires := expiresAt.In(location).Format("02.01.2006 15:04")

	greeting := "Здравствуйте!"
	if fullName != "" {
		greeting = "Здравствуйте, " + fullName + "!"
	}

	text := fmt.Sprintf(
		"%s\n\nЧтобы войти в «%s» без пароля, откройте ссылку:\n%s\n\n"+
			"Ссылка одноразовая и действует до %s.\n"+
			"Если вы не запрашивали вход, просто проигнорируйте это письмо.\n",
		greeting, companyName, link, expires,
	)

	page := fmt.Sprintf(
		"<p>%s</p>"+
			"<p>Чтобы войти в «%s» без пароля, нажмите на ссылку:</p>"+
			"<p><a href=\"%s\">Войти по ссылке</a></p>"+
			"<p>Ссылка одноразовая и действует до %s.</p>"+
			"<p>Если вы не запрашивали вход, просто проигнорируйте это письмо.</p>",
		html.EscapeString(greeting),
		html.EscapeString(companyName),
		html.EscapeString(link),
		html.EscapeString(expires),
	)

	return mailer.Message{
		To:      email,
		Subject: "Ссылка для входа в «" + strings.TrimSpace(companyName) + "»",
		Text:    text,
		HTML:    page,
	}
}

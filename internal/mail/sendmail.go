package mail

import (
	"html/template"

	"github.com/sohamk4/music-server/internal/mail/templates"
	"github.com/wneessen/go-mail"
)

// Config holds SMTP connection details.
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

// SendMail sends an email
func SendMail(cfg Config, to string, subject string, tpl *template.Template, data interface{}) error {
	m := mail.NewMsg()

	if err := m.From(cfg.From); err != nil {
		return err
	}
	if err := m.To(to); err != nil {
		return err
	}

	m.Subject(subject)

	if err := m.SetBodyHTMLTemplate(tpl, data); err != nil {
		return err
	}

	client, err := mail.NewClient(
		cfg.Host,
		mail.WithPort(cfg.Port),
		mail.WithUsername(cfg.Username),
		mail.WithPassword(cfg.Password),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithTLSPolicy(mail.TLSMandatory),
	)
	if err != nil {
		return err
	}

	return client.DialAndSend(m)
}

func NotifyDeveloperLogin(cfg Config, username, email string, IPAddress string) error {
	tpl, err := templates.GetLoginTemplate()
	if err != nil {
		return err
	}

	data := templates.LoginData{
		Username:  username,
		Email:     email,
		IPAddress: IPAddress,
	}

	return SendMail(
		cfg,
		cfg.Username,
		"New User Login - "+username,
		tpl,
		data,
	)
}

func NotifyDeveloperSongCreated(cfg Config, songID int64, userID int64, IPAddress string) error {
	tpl, err := templates.GetSongCreatedTemplate()
	if err != nil {
		return err
	}

	data := templates.SongCreatedData{
		UserID:    userID,
		SongID:    songID,
		IPAddress: IPAddress,
	}

	return SendMail(
		cfg,
		cfg.Username,
		"New Song Created - "+string(userID),
		tpl,
		data,
	)
}

func ParseTemplateFromString(tmplStr string) (*template.Template, error) {
	return template.New("email").Parse(tmplStr)
}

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
func SendMail(cfg Config, subject string, tpl *template.Template, data interface{}, to ...string) error {
	m := mail.NewMsg()

	if err := m.From(cfg.From); err != nil {
		return err
	}
	if err := m.To(to...); err != nil {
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
		"New User Login - "+username,
		tpl,
		data,
		cfg.Username,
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
		"New Song Created - "+string(userID),
		tpl,
		data,
		cfg.Username,
	)
}

func SendDownloadFailureEmail(cfg Config, email, title, cause string) error {
	tpl, err := templates.GetDownloadFailureTemplate()
	if err != nil {
		return err
	}

	data := templates.DownloadFailureData{
		Title: title,
		Cause: cause,
	}

	return SendMail(
		cfg,
		"Audio Download Failed - "+title,
		tpl,
		data,
		cfg.Username,
		email,
	)
}

func SendSongReadyEmail(cfg Config, email, title string, id int64) error {
	tpl, err := templates.GetSongReadyTemplate()
	if err != nil {
		return err
	}

	data := templates.SongReadyData{
		Title: title,
		ID:    id,
	}

	return SendMail(
		cfg,
		"Song Ready - "+title,
		tpl,
		data,
		cfg.Username,
		email,
	)
}
func ParseTemplateFromString(tmplStr string) (*template.Template, error) {
	return template.New("email").Parse(tmplStr)
}

package templates

import "html/template"

type LoginData struct {
	Username  string
	Email     string
	IPAddress string
}

const LoginTemplate = ` 
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>New Login Notification</title>
</head>
<body style="margin:0; padding:30px; background-color:#f4f4f5; font-family:Arial,sans-serif;">
    <div style="max-width:500px; margin:auto; padding:30px; background:#ffffff; border-radius:10px;">

        <h1 style="color:#18181b;">New Login Detected</h1>

        <p style="color:#52525b; font-size:15px;">
            A user has successfully logged into your application.
        </p>

        <h3 style="color:#18181b;">Login Details</h3>

        <p style="color:#52525b;">
            <strong>Username:</strong> {{.Username}}
        </p>

        <p style="color:#52525b;">
            <strong>Email:</strong> {{.Email}}
        </p>

        <p style="color:#52525b;">
            <strong>IP Address:</strong> {{.IPAddress}}
        </p>

        <p style="color:#71717a; font-size:13px; margin-top:30px;">
            This is an automated security notification.
        </p>

    </div>
</body>
</html>
`

func GetLoginTemplate() (*template.Template, error) {
	return template.New("login").Parse(LoginTemplate)
}

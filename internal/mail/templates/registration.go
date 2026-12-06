package templates

import "html/template"

type RegistrationData struct {
	Username string
	Email    string
}

const RegistrationTemplateStr = `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Welcome</title>
</head>
<body style="margin:0; padding:30px; background-color:#f4f4f5; font-family:Arial,sans-serif;">
    <div style="max-width:500px; margin:auto; padding:30px; background:#ffffff; border-radius:10px;">

        <h1 style="color:#18181b;">Welcome, {{.Username}}!</h1>

        <p style="color:#52525b; font-size:15px;">
            Your account has been successfully registered.
            We're glad to have you with us!
        </p>

        <h3 style="color:#18181b;">Account Details</h3>

        <p style="color:#52525b;">
            <strong>Username:</strong> {{.Username}}
        </p>

        <p style="color:#52525b;">
            <strong>Email:</strong> {{.Email}}
        </p>

        <p style="color:#52525b; margin-top:25px;">
            You can now log in and start enjoying your music.
        </p>

        <p style="color:#71717a; font-size:13px; margin-top:30px;">
            If you did not create this account, please contact support.
        </p>

    </div>
</body>
</html>
`

func GetRegistrationTemplate() (*template.Template, error) {
	return template.New("registration").Parse(RegistrationTemplateStr)
}

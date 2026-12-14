package templates

import "html/template"

type DownloadFailureData struct {
	Title string
	Cause string
}

const DownloadFailureTemplate = `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Audio Download Failed</title>
</head>
<body style="font-family: Arial, sans-serif; background-color: #f4f4f4; padding: 20px;">
    <div style="max-width: 500px; margin: auto; background: #ffffff; padding: 25px; border-radius: 8px;">
        <h2 style="color: #d9534f;">Audio Download Failed</h2>
        <p>An audio download could not be completed.</p>

        <table style="width: 100%; border-collapse: collapse;">
            <tr>
                <td style="padding: 10px; border-bottom: 1px solid #eee;"><strong>Song Title</strong></td>
                <td style="padding: 10px; border-bottom: 1px solid #eee;">{{.Title}}</td>
            </tr>
            <tr>
                <td style="padding: 10px; border-bottom: 1px solid #eee;"><strong>Failure Reason</strong></td>
                <td style="padding: 10px; border-bottom: 1px solid #eee;">{{.Cause}}</td>
            </tr>
        </table>

        <p style="color: #888; font-size: 12px; margin-top: 25px;">
            Automated notification from Music Server.
        </p>
    </div>
</body>
</html>
`

func GetDownloadFailureTemplate() (*template.Template, error) {
	return template.New("download_failure").Parse(DownloadFailureTemplate)
}

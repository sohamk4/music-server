package templates

import "html/template"

type SongCreatedData struct {
	SongID    int64
	UserID    int64
	IPAddress string
}

const SongCreatedTemplate = `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>New Song Uploaded</title>
</head>
<body style="font-family: Arial, sans-serif; background-color: #f4f4f4; padding: 20px;">
    <div style="max-width: 500px; margin: auto; background: #ffffff; padding: 25px; border-radius: 8px;">
        <h2 style="color: #333;">New Song Uploaded</h2>
        <p>A user has successfully uploaded a new song.</p>

        <table style="width: 100%; border-collapse: collapse;">
            <tr>
                <td style="padding: 10px; border-bottom: 1px solid #eee;"><strong>Song ID</strong></td>
                <td style="padding: 10px; border-bottom: 1px solid #eee;">{{.SongID}}</td>
            </tr>
            <tr>
                <td style="padding: 10px; border-bottom: 1px solid #eee;"><strong>User ID</strong></td>
                <td style="padding: 10px; border-bottom: 1px solid #eee;">{{.UserID}}</td>
            </tr>
            <tr>
                <td style="padding: 10px; border-bottom: 1px solid #eee;"><strong>IP Address</strong></td>
                <td style="padding: 10px; border-bottom: 1px solid #eee;">{{.IPAddress}}</td>
            </tr>
        </table>

        <p style="color: #888; font-size: 12px; margin-top: 25px;">
            Automated notification from Music Server.
        </p>
    </div>
</body>
</html>
`

func GetSongCreatedTemplate() (*template.Template, error) {
	return template.New("song_created").Parse(SongCreatedTemplate)
}

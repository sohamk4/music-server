package templates

import "html/template"

type SongReadyData struct {
	Title string
	ID    int64
}

const SongReadyTemplate = `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Song Ready</title>
</head>
<body style="font-family: Arial, sans-serif; background-color: #f4f4f4; padding: 20px;">
    <div style="max-width: 500px; margin: auto; background: #ffffff; padding: 25px; border-radius: 8px;">
        <h2 style="color: #28a745;">Song Ready</h2>
        <p>Your song has been successfully downloaded and added to your music library.</p>

        <table style="width: 100%; border-collapse: collapse;">
            <tr>
                <td style="padding: 10px; border-bottom: 1px solid #eee;"><strong>Song Title</strong></td>
                <td style="padding: 10px; border-bottom: 1px solid #eee;">{{.Title}}</td>
            </tr>
            <tr>
                <td style="padding: 10px; border-bottom: 1px solid #eee;"><strong>Song ID</strong></td>
                <td style="padding: 10px; border-bottom: 1px solid #eee;">{{.ID}}</td>
            </tr>
        </table>

        <p style="color: #888; font-size: 12px; margin-top: 25px;">
            Automated notification from Music Server.
        </p>
    </div>
</body>
</html>
`

func GetSongReadyTemplate() (*template.Template, error) {
	return template.New("song_ready").Parse(SongReadyTemplate)
}

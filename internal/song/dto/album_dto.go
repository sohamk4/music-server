package dto

type CreateAlbumInput struct {
	Title       string `json:"title"        validate:"required,min=1,max=255"`
	Artist      string `json:"artist"       validate:"required,min=1,max=255"`
	ReleaseYear *int   `json:"release_year" validate:"omitempty,min=1900,max=2100"`
	CoverFileID *int64 `json:"cover_file_id"` // optional FK
}

// Optional: multipart variant if cover comes as a file
// (you'd upload the file first, get an ID, then set CoverFileID)

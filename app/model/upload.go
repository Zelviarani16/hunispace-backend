package model

type UploadResult struct {
	URL         string `json:"url" example:"/uploads/proofs/3f9a1c0b7d2e4a5f8b6c1d0e9a7b3c2d.jpg"`
	ContentType string `json:"content_type" example:"image/jpeg"`
	Size        int64  `json:"size" example:"183422"`
}
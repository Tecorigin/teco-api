package controller

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

const maxVideoReferenceImageSize = 10 << 20
const maxVideoReferenceVideoSize = 50 << 20

func UploadVideoReferenceImage(c *gin.Context) {
	uploadVideoReference(c, "image")
}

func UploadVideoReferenceVideo(c *gin.Context) {
	uploadVideoReference(c, "video")
}

func UploadTemporaryFile(c *gin.Context) {
	uploadVideoReference(c, "")
}

type temporaryUpload struct {
	DownloadURL string `json:"download_url"`
	ExpiresAt   int64  `json:"expires_at,omitempty"`
}

func uploadVideoReference(c *gin.Context, kind string) {
	result, status, err := forwardVideoReference(c, os.Getenv("UPLOAD_BASE_URL"), os.Getenv("UPLOAD_API_KEY"), kind)
	if err != nil {
		c.JSON(status, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func forwardVideoReference(c *gin.Context, baseURLs, key, kind string) (temporaryUpload, int, error) {
	var result temporaryUpload
	maxSize := maxVideoReferenceImageSize
	if kind != "image" {
		maxSize = maxVideoReferenceVideoSize
	}
	endpoints, err := common.ParseUploadBaseURLs(baseURLs)
	if err != nil || len(endpoints) == 0 || strings.TrimSpace(key) == "" {
		return result, http.StatusServiceUnavailable, fmt.Errorf("file upload is not configured")
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, int64(maxSize+(64<<10)))
	form, err := c.Request.MultipartReader()
	if err != nil {
		return result, http.StatusBadRequest, fmt.Errorf("invalid multipart upload")
	}
	part, err := form.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		return result, http.StatusBadRequest, fmt.Errorf("file is required")
	}
	media, err := io.ReadAll(io.LimitReader(part, int64(maxSize+1)))
	if len(media) > maxSize {
		return result, http.StatusRequestEntityTooLarge, fmt.Errorf("file exceeds %d MB", maxSize>>20)
	}
	if err != nil {
		return result, http.StatusBadRequest, fmt.Errorf("invalid multipart upload")
	}
	var filename string
	contentType := http.DetectContentType(media)
	if kind == "" {
		if strings.HasPrefix(contentType, "image/") {
			kind = "image"
		} else {
			kind = "video"
		}
	}
	if kind == "video" {
		switch {
		case len(media) >= 16 && string(media[4:12]) == "ftypqt  ":
			filename = "reference.mov"
			contentType = "video/quicktime"
		case contentType == "video/mp4":
			filename = "reference.mp4"
		default:
			return result, http.StatusUnsupportedMediaType, fmt.Errorf("unsupported file type")
		}
	} else {
		if len(media) > maxVideoReferenceImageSize {
			return result, http.StatusRequestEntityTooLarge, fmt.Errorf("image exceeds 10 MB")
		}
		switch contentType {
		case "image/jpeg":
			filename = "reference.jpg"
		case "image/png":
			filename = "reference.png"
		case "image/webp":
			filename = "reference.webp"
		default:
			return result, http.StatusUnsupportedMediaType, fmt.Errorf("unsupported file type")
		}
	}
	var envelope bytes.Buffer
	writer := multipart.NewWriter(&envelope)
	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filename}))
	partHeader.Set("Content-Type", contentType)
	_, err = writer.CreatePart(partHeader)
	if err != nil {
		return result, http.StatusBadRequest, fmt.Errorf("invalid multipart upload")
	}
	headerSize := envelope.Len()
	if err := writer.Close(); err != nil {
		return result, http.StatusInternalServerError, fmt.Errorf("could not prepare file upload")
	}
	client := http.Client{Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, endpoint := range endpoints {
		if c.Request.Context().Err() != nil {
			break
		}
		body := io.MultiReader(bytes.NewReader(envelope.Bytes()[:headerSize]), bytes.NewReader(media), bytes.NewReader(envelope.Bytes()[headerSize:]))
		req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, endpoint.JoinPath("api/upload").String(), body)
		if err != nil {
			return result, http.StatusServiceUnavailable, fmt.Errorf("file upload is not configured")
		}
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.ContentLength = int64(envelope.Len() + len(media))
		req.Header.Set("X-Upload-Token", key)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			if resp.StatusCode >= 500 && resp.StatusCode < 600 {
				continue
			}
			if resp.StatusCode == http.StatusRequestEntityTooLarge {
				return result, http.StatusRequestEntityTooLarge, fmt.Errorf("file exceeds the upload service limit")
			}
			return result, http.StatusBadGateway, fmt.Errorf("file upload failed")
		}
		err = common.DecodeJson(io.LimitReader(resp.Body, 64<<10), &result)
		_ = resp.Body.Close()
		if err != nil {
			return result, http.StatusBadGateway, fmt.Errorf("file upload failed")
		}
		link, err := url.Parse(result.DownloadURL)
		if err != nil || link.Hostname() == "" || (link.Scheme != "http" && link.Scheme != "https") || link.User != nil {
			return result, http.StatusBadGateway, fmt.Errorf("file upload returned an invalid download URL")
		}
		return result, http.StatusOK, nil
	}
	return result, http.StatusBadGateway, fmt.Errorf("file upload failed")
}

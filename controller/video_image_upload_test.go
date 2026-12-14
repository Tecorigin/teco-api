package controller

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUploadVideoReferenceImage(t *testing.T) {
	t.Setenv("UPLOAD_API_KEY", "test-upload-token")
	image, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+WAFsAAAAASUVORK5CYII=")
	require.NoError(t, err)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST /api/upload", r.Method+" "+r.URL.Path)
		assert.Equal(t, "test-upload-token", r.Header.Get("X-Upload-Token"))
		file, header, err := r.FormFile("file")
		if !assert.NoError(t, err) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		actual, err := io.ReadAll(file)
		assert.NoError(t, err)
		assert.Equal(t, "reference.png", header.Filename)
		assert.Equal(t, image, actual)
		fmt.Fprint(w, `{"download_url":"https://files.example.com/d/signed","saved_path":"private.png"}`)
	}))
	t.Cleanup(upstream.Close)
	t.Setenv("UPLOAD_BASE_URL", upstream.URL)
	for _, test := range []struct {
		name   string
		data   []byte
		status int
	}{
		{"valid PNG", image, http.StatusOK},
		{"spoofed PNG", []byte("not an image"), http.StatusUnsupportedMediaType},
		{"oversized PNG", append(bytes.Clone(image), make([]byte, maxVideoReferenceImageSize)...), http.StatusRequestEntityTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "reference.png")
			require.NoError(t, err)
			_, err = part.Write(test.data)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/api/video/reference-image", &body)
			ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
			UploadVideoReferenceImage(ctx)
			require.Equal(t, test.status, recorder.Code)
			if test.status == http.StatusOK {
				assert.JSONEq(t, `{"success":true,"data":{"download_url":"https://files.example.com/d/signed"}}`, recorder.Body.String())
			}
		})
	}
}

func TestUploadVideoReferenceFailover(t *testing.T) {
	t.Setenv("UPLOAD_API_KEY", "test-upload-token")
	image := []byte("\x89PNG\r\n\x1a\n")
	const signedPath = "/d/signed%2Fvalue?expires=123&signature=a%2Bb"
	for _, test := range []struct {
		name      string
		primary   int
		translate string
		want      int
	}{
		{"failover keeps original URL when translation enabled", http.StatusServiceUnavailable, "true", http.StatusOK},
		{"failover keeps original URL by default", http.StatusBadGateway, "", http.StatusOK},
		{"file too large stops failover", http.StatusRequestEntityTooLarge, "true", http.StatusRequestEntityTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.primary)
			}))
			defer primary.Close()
			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.StatusOK, test.want, "unexpected failover")
				assert.Equal(t, "/api/upload", r.URL.Path)
				assert.Equal(t, "test-upload-token", r.Header.Get("X-Upload-Token"))
				file, _, err := r.FormFile("file")
				if !assert.NoError(t, err) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				defer file.Close()
				data, err := io.ReadAll(file)
				assert.NoError(t, err)
				assert.Equal(t, image, data)
				fmt.Fprintf(w, `{"download_url":%q,"expires_at":123}`, "https://files.example.com"+signedPath)
			}))
			defer backup.Close()
			t.Setenv("UPLOAD_BASE_URL", primary.URL+", "+backup.URL+"/")
			t.Setenv("TRANS_BASE_URL", test.translate)
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "reference.png")
			require.NoError(t, err)
			_, err = part.Write(image)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/api/video/reference-image", &body)
			ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
			UploadVideoReferenceImage(ctx)
			require.Equal(t, test.want, recorder.Code)
			if test.want == http.StatusOK {
				host := "https://files.example.com"
				assert.JSONEq(t, fmt.Sprintf(`{"success":true,"data":{"download_url":%q,"expires_at":123}}`, host+signedPath), recorder.Body.String())
			}
		})
	}
}

func TestUploadVideoReferenceVideo(t *testing.T) {
	t.Setenv("UPLOAD_API_KEY", "test-upload-token")
	for _, test := range []struct {
		brand, filename, mediaType string
	}{
		{"mp42", "reference.mp4", "video/mp4"},
		{"qt  ", "reference.mov", "video/quicktime"},
	} {
		t.Run(test.filename, func(t *testing.T) {
			video := []byte("\x00\x00\x00\x14ftyp" + test.brand + "\x00\x00\x00\x00" + test.brand)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "POST /api/upload", r.Method+" "+r.URL.Path)
				assert.Equal(t, "test-upload-token", r.Header.Get("X-Upload-Token"))
				file, header, err := r.FormFile("file")
				if !assert.NoError(t, err) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				defer file.Close()
				actual, err := io.ReadAll(file)
				assert.NoError(t, err)
				assert.Equal(t, video, actual)
				assert.Equal(t, test.filename, header.Filename)
				assert.Equal(t, test.mediaType, header.Header.Get("Content-Type"))
				fmt.Fprint(w, `{"download_url":"https://files.example.com/d/video","expires_at":1796889600,"saved_path":"private.mp4"}`)
			}))
			t.Cleanup(upstream.Close)
			t.Setenv("UPLOAD_BASE_URL", upstream.URL)
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "clip")
			require.NoError(t, err)
			_, err = part.Write(video)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/api/files/upload", &body)
			ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
			UploadTemporaryFile(ctx)
			require.Equal(t, http.StatusOK, recorder.Code)
			assert.JSONEq(t, `{"success":true,"data":{"download_url":"https://files.example.com/d/video","expires_at":1796889600}}`, recorder.Body.String())
		})
	}
}

package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"slices"

	"github.com/bootdotdev/learn-file-storage-s3-golang-starter/internal/auth"
	"github.com/google/uuid"
)

func (cfg *apiConfig) handlerUploadThumbnail(w http.ResponseWriter, r *http.Request) {
	videoIDString := r.PathValue("videoID")
	videoID, err := uuid.Parse(videoIDString)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid ID", err)
		return
	}

	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldn't find JWT", err)
		return
	}

	userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldn't validate JWT", err)
		return
	}

	fmt.Println("uploading thumbnail for video", videoID, "by user", userID)

	const maxMemory = 10 << 20
	r.ParseMultipartForm(maxMemory)

	thumbnailUpload, thumbnailFileHeader, err := r.FormFile("thumbnail")
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Couldn't parse thumbnail file", err)
		return
	}

	thumbnailUploadMediaType := thumbnailFileHeader.Header.Get("Content-Type")

	dbVideo, err := cfg.db.GetVideo(videoID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't get video", err)
		return
	}

	if dbVideo.UserID != userID {
		respondWithError(w, http.StatusUnauthorized, "Video does not belong to the auth user", nil)
		return
	}

	mediatype, _, err := mime.ParseMediaType(thumbnailUploadMediaType)
	if err != nil || !slices.Contains([]string{"image/jpeg", "image/png"}, mediatype) {
		respondWithError(w, http.StatusBadRequest, "Invalid thumbnail media type", err)
		return
	}
	extensions, err := mime.ExtensionsByType(mediatype)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid thumbnail media type", err)
		return
	}

	assetsRoot, err := os.OpenRoot(cfg.assetsRoot)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't open assets root", err)
		return
	}
	defer assetsRoot.Close()
	thumbnailFilenameData := make([]byte, 32)
	if _, err := rand.Read(thumbnailFilenameData); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't create random thumbnail filename", err)
		return
	}
	thumbnailFilename := base64.RawURLEncoding.EncodeToString(thumbnailFilenameData)
	thumbnailFile, err := assetsRoot.Create(thumbnailFilename + extensions[0])
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't create thumbnail file", err)
		return
	}
	defer thumbnailFile.Close()
	if _, err := io.Copy(thumbnailFile, thumbnailUpload); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't write thumbnail file", err)
		return
	}
	if err := thumbnailFile.Close(); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't save thumbnail file", err)
		return
	}

	thumbnailURL := fmt.Sprintf("http://localhost:%s/assets/%s%s", cfg.port, thumbnailFilename, extensions[0])

	dbVideo.ThumbnailURL = &thumbnailURL

	if err := cfg.db.UpdateVideo(dbVideo); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't update video", err)
		return
	}

	respondWithJSON(w, http.StatusOK, dbVideo)
}

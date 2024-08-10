package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"log"
	"net/http"
	"os"
	"time"

	tutils "github.com/TeddiO/tUtils"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var (
	appApiKey string
	s3Config  *aws.Config
	s3keyId   string
	s3AppKey  string
)

func init() {
	appApiKey = tutils.GetDockerSecret("replay-processor-api-key")
	if appApiKey == "" {
		appApiKey = tutils.GetEnvVar("REPLAY_PROCESSOR_API_KEY", "")
	}

	s3keyId = tutils.GetDockerSecret("replay-processor-s3-key-id")
	if s3keyId == "" {
		s3keyId = tutils.GetEnvVar("REPLAY_PROCESSOR_S3_KEY_ID", "")
	}

	s3AppKey = tutils.GetDockerSecret("replay-processor-s3-app-key")
	if s3AppKey == "" {
		s3AppKey = tutils.GetEnvVar("REPLAY_PROCESS_S3_APP_KEY", "")
	}

	s3Config = &aws.Config{
		Credentials:  credentials.NewStaticCredentialsProvider(s3keyId, s3AppKey, ""),
		BaseEndpoint: aws.String(tutils.GetEnvVar("REPLAY_PROCESS_TARGET_S3_ENDPOINT", "https://c4a5f86d921be9e8ab474ea43d810b29.r2.cloudflarestorage.com")),
		Region:       tutils.GetEnvVar("REPLAY_PROCESS_TARGET_S3_REGION", "auto"),
	}
}

func validateAPIKey(r *http.Request) bool {
	return r.Header.Get("x-api-key") == appApiKey
}

type RequestPayload struct {
	Filename string `json:"filename,omitempty"`
	Name     string `json:"name,omitempty"`
	Data     string `json:"data,omitempty"`
}

func compressData(data string) ([]byte, error) {
	var buf bytes.Buffer
	gzipWriter := gzip.NewWriter(&buf)
	_, err := gzipWriter.Write([]byte(data))
	if err != nil {
		return nil, err
	}
	if err = gzipWriter.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func uploadToS3(ctx context.Context, client *s3.Client, bucket string, key string, content []byte) error {
	_, err := client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   bytes.NewReader(content),
	})
	return err
}

func uploadHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !validateAPIKey(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Parse the form data
	err := r.ParseForm()
	if err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	// Retrieve the form values
	filename := r.FormValue("filename")
	name := r.FormValue("name")
	data := r.FormValue("data")

	// Ensure that the data is provided
	if data == "" {
		http.Error(w, "Data field is required", http.StatusBadRequest)
		return
	}

	// Compress the data
	compressedData, err := compressData(data)
	if err != nil {
		http.Error(w, "Failed to compress data", http.StatusInternalServerError)
		return
	}

	// Determine the final file name (minus extension)
	finalFileName := filename
	if name != "" {
		finalFileName = name
	}

	// Append .gz to the original file name while preserving the original file extension
	finalFileName += ".gz"

	client := s3.NewFromConfig(*s3Config)

	err = uploadToS3(r.Context(), client, os.Getenv("S3_BUCKET_NAME"), finalFileName, compressedData)
	if err != nil {
		http.Error(w, "Failed to upload file", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte("File uploaded successfully"))
}

func main() {

	serverRouter := http.NewServeMux()
	server := &http.Server{
		Addr:         tutils.GetEnvVar("APP_PORT_BINDING", ":8080"),
		ReadTimeout:  25 * time.Second,
		WriteTimeout: 25 * time.Second,
		Handler:      serverRouter,
	}

	serverRouter.HandleFunc(tutils.GetEnvVar("APP_PATH_BINDING", "/"), uploadHandler)

	log.Fatal(server.ListenAndServe())
}

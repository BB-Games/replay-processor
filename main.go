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
	log.Println("Initializing application secrets and S3 configuration...")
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
	log.Println("Application initialized successfully.")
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
	start := time.Now()
	log.Println("Compressing data...")

	var buf bytes.Buffer
	gzipWriter := gzip.NewWriter(&buf)
	_, err := gzipWriter.Write([]byte(data))
	if err != nil {
		log.Println("Error during data compression:", err)
		return nil, err
	}
	if err = gzipWriter.Close(); err != nil {
		log.Println("Error closing gzip writer:", err)
		return nil, err
	}

	duration := time.Since(start)
	log.Printf("Data compressed successfully in %s.\n", duration)
	return buf.Bytes(), nil
}

func uploadToS3(ctx context.Context, client *s3.Client, bucket string, key string, content []byte) error {
	start := time.Now()
	log.Printf("Uploading file to S3: bucket=%s, key=%s\n", bucket, key)

	_, err := client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   bytes.NewReader(content),
	})
	if err != nil {
		log.Println("Error uploading file to S3:", err)
		return err
	}

	duration := time.Since(start)
	log.Printf("File uploaded to S3 successfully in %s.\n", duration)
	return nil
}

func uploadHandler(w http.ResponseWriter, r *http.Request) {
	log.Println("Processing upload request...")

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !validateAPIKey(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	err := r.ParseForm()
	if err != nil {
		log.Println("Error parsing form data:", err)
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	filename := r.FormValue("filename")
	name := r.FormValue("name")
	data := r.FormValue("data")

	if data == "" {
		log.Println("Data field is missing.")
		http.Error(w, "Data field is required", http.StatusBadRequest)
		return
	}

	compressedData, err := compressData(data)
	if err != nil {
		log.Println("Failed to compress data:", err)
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

	log.Printf("Starting S3 upload for file: %s\n", finalFileName)
	err = uploadToS3(r.Context(), client, os.Getenv("S3_BUCKET_NAME"), finalFileName, compressedData)
	if err != nil {
		log.Println("Failed to upload file to S3:", err)
		http.Error(w, "Failed to upload file", http.StatusInternalServerError)
		return
	}

	log.Println("Request processed successfully.")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("File uploaded successfully"))
}

func main() {
	log.Println("Starting server...")

	serverRouter := http.NewServeMux()
	server := &http.Server{
		Addr:         tutils.GetEnvVar("APP_PORT_BINDING", ":8080"),
		ReadTimeout:  25 * time.Second,
		WriteTimeout: 25 * time.Second,
		Handler:      serverRouter,
	}

	serverRouter.HandleFunc(tutils.GetEnvVar("APP_PATH_BINDING", "/"), uploadHandler)

	log.Println("Server is ready and listening.")
	log.Fatal(server.ListenAndServe())
}

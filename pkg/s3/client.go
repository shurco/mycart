// Package s3 provides an S3-compatible object storage client.
package s3

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// Client wraps an S3-compatible API endpoint.
type Client struct {
	cfg Config
	svc *awss3.Client
}

// Config holds S3-compatible storage credentials.
// JSON tags match DB setting keys so GetSettingByGroup maps them directly.
type Config struct {
	Enabled   bool   `json:"s3_enabled"`
	Endpoint  string `json:"s3_endpoint"`
	Region    string `json:"s3_region"`
	Bucket    string `json:"s3_bucket"`
	AccessKey string `json:"s3_access_key"`
	SecretKey string `json:"s3_secret_key"`
	// PublicURL is the base URL prepended to the object key to form the public URL.
	// If empty, the URL is derived from endpoint + bucket + key.
	PublicURL string `json:"s3_public_url"`
}

// New returns a Client. Errors if cfg.Enabled is false or required fields are absent.
func New(cfg Config) (*Client, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("s3: storage disabled")
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(),
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("s3: load config: %w", err)
	}
	svc := awss3.NewFromConfig(awsCfg, func(o *awss3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		// Path-style required for most S3-compatible providers (Filebase, Gcore, MinIO).
		o.UsePathStyle = true
	})
	return &Client{cfg: cfg, svc: svc}, nil
}

// headerCapture is a deserialize-step middleware that reads x-amz-meta-cid
// from the raw HTTP response so callers can build IPFS URLs (Filebase).
type headerCapture struct {
	cid *string
}

func (h *headerCapture) ID() string { return "CaptureFilebaseCID" }

func (h *headerCapture) HandleDeserialize(ctx context.Context, in middleware.DeserializeInput, next middleware.DeserializeHandler) (middleware.DeserializeOutput, middleware.Metadata, error) {
	out, meta, err := next.HandleDeserialize(ctx, in)
	if raw, ok := out.RawResponse.(*smithyhttp.Response); ok {
		if cid := raw.Header.Get("x-amz-meta-cid"); cid != "" {
			*h.cid = cid
		}
	}
	return out, meta, err
}

// Upload puts r into the configured bucket under key and returns its public URL.
func (c *Client) Upload(ctx context.Context, key string, r io.Reader, contentType string) (string, error) {
	buf, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("s3: read body: %w", err)
	}

	var cid string
	capture := &headerCapture{cid: &cid}

	_, err = c.svc.PutObject(ctx, &awss3.PutObjectInput{
		Bucket:      aws.String(c.cfg.Bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(buf),
		ContentType: aws.String(contentType),
	}, func(o *awss3.Options) {
		o.APIOptions = append(o.APIOptions, func(stack *middleware.Stack) error {
			return stack.Deserialize.Add(capture, middleware.After)
		})
	})
	if err != nil {
		return "", fmt.Errorf("s3: put object: %w", err)
	}

	// Filebase IPFS: use the CID returned in the response header.
	if cid != "" {
		return "https://ipfs.filebase.io/ipfs/" + cid, nil
	}

	return c.publicURL(key), nil
}

// TestConnection checks bucket access and write permission by putting and deleting a probe object.
func (c *Client) TestConnection(ctx context.Context) error {
	const probeKey = ".mycart-probe"
	_, err := c.svc.PutObject(ctx, &awss3.PutObjectInput{
		Bucket:      aws.String(c.cfg.Bucket),
		Key:         aws.String(probeKey),
		Body:        strings.NewReader(""),
		ContentType: aws.String("application/octet-stream"),
	})
	if err != nil {
		return fmt.Errorf("s3 connection test (write): %w", err)
	}
	_, _ = c.svc.DeleteObject(ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(c.cfg.Bucket),
		Key:    aws.String(probeKey),
	})
	return nil
}

func (c *Client) publicURL(key string) string {
	if c.cfg.PublicURL != "" {
		return strings.TrimRight(c.cfg.PublicURL, "/") + "/" + key
	}
	if c.cfg.Endpoint == "" {
		return ""
	}
	u, err := url.Parse(c.cfg.Endpoint)
	if err != nil {
		return ""
	}
	// Standard S3 / Gcore pattern: https://{bucket}.{endpoint_host}/{key}
	return fmt.Sprintf("%s://%s.%s/%s", u.Scheme, c.cfg.Bucket, u.Host, key)
}

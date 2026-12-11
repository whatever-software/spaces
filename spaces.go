// Package spaces is the little bit of S3-compatible object storage (such as
// DigitalOcean Spaces) that a small web service repeats: read a JSON object,
// write a JSON object, and tell a missing key apart from a storage that could
// not answer.
//
// It works on an *s3.S3 client from github.com/aws/aws-sdk-go that you build
// and configure yourself (endpoint, region, credentials), and on the one
// bucket named by Bucket.
package spaces

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	awss3 "github.com/aws/aws-sdk-go/service/s3"
)

// Bucket is the one bucket every call reads and writes. Set it once, at
// start-up, before any call; it is not safe to change while calls run.
var Bucket = "bucket"

// MaxObject is the most we will read off a single key.
const MaxObject = 1 << 20

// ErrNotFound is a key that is not there — which is not the same as a storage
// that could not answer, and callers lean on the difference.
var ErrNotFound = errors.New("not found")

// GetJSON reads one object into v.
func GetJSON(storage *awss3.S3, key string, v any) error {
	raw, err := Get(storage, key)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// Get reads one object's bytes, at most MaxObject of them. A missing key is
// ErrNotFound.
func Get(storage *awss3.S3, key string) ([]byte, error) {
	out, err := storage.GetObject(&awss3.GetObjectInput{
		Bucket: aws.String(Bucket), Key: aws.String(key),
	})
	if err != nil {
		var aerr awserr.Error
		if errors.As(err, &aerr) && (aerr.Code() == awss3.ErrCodeNoSuchKey || aerr.Code() == "NotFound") {
			return nil, ErrNotFound
		}
		return nil, err
	}
	defer out.Body.Close()
	return io.ReadAll(io.LimitReader(out.Body, MaxObject))
}

// PutJSON writes v to one object.
func PutJSON(storage *awss3.S3, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return Put(storage, key, raw, "application/json")
}

// Put writes raw bytes to one object, with the content type given.
func Put(storage *awss3.S3, key string, raw []byte, contentType string) error {
	_, err := storage.PutObject(&awss3.PutObjectInput{
		Bucket: aws.String(Bucket), Key: aws.String(key),
		Body:        aws.ReadSeekCloser(bytes.NewReader(raw)),
		ContentType: aws.String(contentType),
	})
	return err
}

// ErrExists is a create-if-absent write that found the key already there.
var ErrExists = errors.New("already there")

// PutIfAbsent writes raw bytes to one object only if no object is there yet:
// the put carries If-None-Match: *, and a store that honours it answers 412
// for a key that exists, which is ErrExists. A store that ignores the header
// writes anyway, so a caller that must have one writer also keeps to one
// (a single instance that alone makes the object, say) and reads the key
// back after, taking what is kept as the truth.
func PutIfAbsent(storage *awss3.S3, key string, raw []byte, contentType string) error {
	req, _ := storage.PutObjectRequest(&awss3.PutObjectInput{
		Bucket: aws.String(Bucket), Key: aws.String(key),
		Body:        aws.ReadSeekCloser(bytes.NewReader(raw)),
		ContentType: aws.String(contentType),
	})
	req.HTTPRequest.Header.Set("If-None-Match", "*")
	if err := req.Send(); err != nil {
		var rf awserr.RequestFailure
		if errors.As(err, &rf) && rf.StatusCode() == 412 {
			return ErrExists
		}
		return err
	}
	return nil
}

# spaces

Read and write JSON objects in S3-compatible storage
(DigitalOcean Spaces, AWS S3, MinIO) with aws-sdk-go.
A missing key is `ErrNotFound`, apart from a store that could not answer.

## Install

```sh
go get github.com/whatever-software/spaces@v0.1.0
```

Go 1.25 or newer.

## Example

```go
sess := session.Must(
  session.NewSession(&aws.Config{
    Region: aws.String("us-east-1"),
    Endpoint: aws.String(
      "https://s3.example.com"),
    S3ForcePathStyle: aws.Bool(true),
    Credentials: credentials.
      NewStaticCredentials(
        os.Getenv("S3_KEY"),
        os.Getenv("S3_SECRET"), ""),
  }))
client := s3.New(sess)

// once, at start-up
spaces.Bucket = "my-bucket"

var cfg Config
err := spaces.GetJSON(client,
  "app/config.json", &cfg)
if errors.Is(err, spaces.ErrNotFound) {
  cfg = Config{} // not written yet
} else if err != nil {
  return err // the store failed
}
err = spaces.PutJSON(client,
  "app/config.json", cfg)
```

## API

- `Get`, `GetJSON`: read one object, at most
  `MaxObject` (1 MiB) bytes.
- `Put`, `PutJSON`: write one object.
- `PutIfAbsent`: write only if no object is there
  (`If-None-Match: *`); `ErrExists` if one is.
  A store that ignores the header writes anyway.
- `Bucket`: the one bucket every call uses.

## What it does not do

- Lists, deletes, multipart, streaming:
  use the SDK client directly.
- More than one bucket at a time.
- Build or configure the client for you.

For tests, `github.com/whatever-software/testkit`
has an in-memory S3 server this works against.

## Versions

v0.x: the API may change between minor versions.

## License

MIT, © 2026 Whatever Software LLC. See LICENSE.

package applicationclient

import (
	"bytes"
	"fmt"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strings"
	"unicode/utf8"
)

type InvokeFile struct {
	Path        string
	Filename    string
	ContentType string
	Data        []byte
}

type InvokeFileMapping struct {
	Part string `json:"part"`
	Path string `json:"path"`
}

func ValidInvokeFileHeaders(filename, contentType string) bool {
	valid := func(value string) bool {
		return value != "" && utf8.ValidString(value) && strings.IndexFunc(value, func(r rune) bool {
			return r < 0x20 || r == 0x7f
		}) < 0
	}
	if !valid(filename) || !valid(contentType) {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && strings.Contains(mediaType, "/")
}

// EncodeInvokeMultipart writes the common Invoke format with generated part names.
func EncodeInvokeMultipart(files []InvokeFile, metadata func([]InvokeFileMapping) ([]byte, error)) (string, []byte, error) {
	mappings := make([]InvokeFileMapping, len(files))
	for i, file := range files {
		if !ValidInvokeFileHeaders(file.Filename, file.ContentType) {
			return "", nil, fmt.Errorf("invalid filename or content type for invocation file %d", i+1)
		}
		mappings[i] = InvokeFileMapping{Part: fmt.Sprintf("file-%02d", i+1), Path: file.Path}
	}
	request, err := metadata(mappings)
	if err != nil {
		return "", nil, err
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="request"`},
		"Content-Type":        {"application/json"},
	})
	if err != nil {
		return "", nil, err
	}
	if _, err := part.Write(request); err != nil {
		return "", nil, err
	}
	for i, file := range files {
		disposition := mime.FormatMediaType("form-data", map[string]string{"name": mappings[i].Part, "filename": file.Filename})
		part, err := writer.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {disposition},
			"Content-Type":        {file.ContentType},
		})
		if err != nil {
			return "", nil, err
		}
		if _, err := part.Write(file.Data); err != nil {
			return "", nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return "", nil, err
	}
	return writer.FormDataContentType(), body.Bytes(), nil
}

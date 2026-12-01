package cloudbackend

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

const (
	invokeBodyLimit = 20 << 20
	invokeFileLimit = 25
)

const errInvalidInvocationMultipart = invalidApplicationInput("Send one application/json request part and exactly one named file part for each file mapping.")
const errInvalidInvocationPath = invalidApplicationInput("Use a distinct JSON Pointer relative to input for each file.")

type invocationRejection struct {
	status  int
	reason  string
	message string
}

func (rejection invocationRejection) Error() string { return rejection.message }

var (
	errInvokeBodyTooLarge = invocationRejection{http.StatusRequestEntityTooLarge, "body_too_large",
		"The Invoke body exceeds 20,971,520 bytes. The skill did not start."}
	errInvokeTooManyFiles = invocationRejection{http.StatusRequestEntityTooLarge, "too_many_files",
		"The Invoke request exceeds 25 uploaded files. The skill did not start."}
)

type invocationBody struct {
	mediaType string
	source    io.Reader
}

type invocationInput struct {
	Skill  string
	Input  json.RawMessage
	Caller json.RawMessage
	Files  []applicationclient.InvokeFile
}

func readInvocationBody(body invocationBody) (invocationInput, error) {
	mediaType, parameters, err := mime.ParseMediaType(body.mediaType)
	if err != nil || (mediaType != "application/json" && mediaType != "multipart/form-data") {
		return invocationInput{}, invalidApplicationInput("Send Invoke as application/json or multipart/form-data.")
	}
	data, err := io.ReadAll(io.LimitReader(body.source, invokeBodyLimit+1))
	if len(data) > invokeBodyLimit {
		return invocationInput{}, errInvokeBodyTooLarge
	}
	if err != nil {
		return invocationInput{}, invalidApplicationInput("Could not read the Invoke body.")
	}
	if mediaType == "multipart/form-data" {
		if parameters["boundary"] == "" {
			return invocationInput{}, errInvalidInvocationMultipart
		}
		return readMultipartInvoke(data, parameters["boundary"])
	}
	input, files, err := readInvokeMetadata(data)
	if len(files) != 0 {
		return invocationInput{}, errInvalidInvocationMultipart
	}
	return input, err
}

func readInvokeMetadata(data []byte) (invocationInput, json.RawMessage, error) {
	object, err := decodeUniqueInvokeObject(data)
	if err != nil {
		return invocationInput{}, nil, errInvalidInvocation
	}
	input := invocationInput{Input: object["input"], Caller: object["caller"]}
	if json.Unmarshal(object["skill"], &input.Skill) != nil || strings.TrimSpace(input.Skill) == "" ||
		!validJSONUnicodeEscapes(object["skill"]) || !isInvocationInputObject(input.Input) {
		return invocationInput{}, nil, errInvalidInvocation
	}
	return input, object["files"], nil
}

func isInvocationInputObject(raw json.RawMessage) bool {
	object := bytes.TrimSpace(raw)
	return len(object) > 0 && object[0] == '{' && utf8.Valid(object) && json.Valid(object)
}

// Decode envelope and mapping keys without allowing a repeated key to replace
// a part reference. Ordinary tool inputs retain their raw JSON representation.
func decodeUniqueInvokeObject(data []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	open, err := decoder.Token()
	if err != nil || open != json.Delim('{') || !utf8.Valid(data) {
		return nil, errInvalidInvocation
	}
	values := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || values[key] != nil {
			return nil, errInvalidInvocation
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, errInvalidInvocation
		}
		values[key] = value
	}
	closeToken, err := decoder.Token()
	if err != nil || closeToken != json.Delim('}') || decoder.Decode(new(json.RawMessage)) != io.EOF {
		return nil, errInvalidInvocation
	}
	return values, nil
}

func readMultipartInvoke(data []byte, boundary string) (invocationInput, error) {
	// NextRawPart can return EOF for absent headers after a non-final boundary.
	// Reserve EOF for a recognized closing boundary, including one at end of body.
	source := io.Reader(bytes.NewReader(data))
	end := bytes.TrimRight(data, " \t")
	closing := "--" + boundary + "--"
	switch {
	case bytes.HasSuffix(end, []byte("\r\n"+closing)):
		source = io.MultiReader(source, strings.NewReader("\r\n"))
	case bytes.HasSuffix(end, []byte("\n"+closing)):
		source = io.MultiReader(source, strings.NewReader("\n"))
	}
	reader := multipart.NewReader(io.MultiReader(source, incompleteInvokeMultipart{}), boundary)
	var metadata []byte
	uploads := make(map[string]applicationclient.InvokeFile)
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return invocationInput{}, errInvalidInvocationMultipart
		}
		disposition, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		name, filename := params["name"], params["filename"]
		contentType := part.Header.Get("Content-Type")
		if err != nil || disposition != "form-data" || name == "" ||
			len(part.Header.Values("Content-Disposition")) != 1 || len(part.Header.Values("Content-Type")) != 1 ||
			len(part.Header.Values("Content-Transfer-Encoding")) != 0 {
			return invocationInput{}, errInvalidInvocationMultipart
		}
		if name == "request" {
			partMedia, _, err := mime.ParseMediaType(contentType)
			if err != nil || partMedia != "application/json" || filename != "" || metadata != nil {
				return invocationInput{}, errInvalidInvocationMultipart
			}
			metadata, err = io.ReadAll(part)
			if err != nil {
				return invocationInput{}, errInvalidInvocationMultipart
			}
			continue
		}
		if len(uploads) == invokeFileLimit {
			return invocationInput{}, errInvokeTooManyFiles
		}
		if _, duplicate := uploads[name]; duplicate || !applicationclient.ValidInvokeFileHeaders(filename, contentType) {
			return invocationInput{}, errInvalidInvocationMultipart
		}
		payload, err := io.ReadAll(part)
		if err != nil {
			return invocationInput{}, errInvalidInvocationMultipart
		}
		uploads[name] = applicationclient.InvokeFile{Filename: filename, ContentType: contentType, Data: payload}
	}
	if metadata == nil {
		return invocationInput{}, errInvalidInvocationMultipart
	}
	input, files, err := readInvokeMetadata(metadata)
	if err != nil {
		return invocationInput{}, err
	}
	input.Files, err = mapInvokeUploads(files, uploads)
	return input, err
}

type incompleteInvokeMultipart struct{}

func (incompleteInvokeMultipart) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func mapInvokeUploads(raw json.RawMessage, uploads map[string]applicationclient.InvokeFile) ([]applicationclient.InvokeFile, error) {
	var mappings []json.RawMessage
	if raw != nil && (json.Unmarshal(raw, &mappings) != nil || mappings == nil) || len(mappings) != len(uploads) {
		return nil, errInvalidInvocationMultipart
	}
	result := make([]applicationclient.InvokeFile, 0, len(mappings))
	paths := make(map[string]bool, len(mappings))
	for _, data := range mappings {
		mapping, err := decodeUniqueInvokeObject(data)
		var part, path string
		if err != nil || json.Unmarshal(mapping["part"], &part) != nil ||
			!validJSONUnicodeEscapes(mapping["part"]) || json.Unmarshal(mapping["path"], &path) != nil {
			return nil, errInvalidInvocationMultipart
		}
		file, found := uploads[part]
		if !found {
			return nil, errInvalidInvocationMultipart
		}
		if !validJSONUnicodeEscapes(mapping["path"]) || !validInvokePointer(path) || paths[path] {
			return nil, errInvalidInvocationPath
		}
		paths[path] = true
		delete(uploads, part)
		file.Path = path
		result = append(result, file)
	}
	return result, nil
}

func validInvokePointer(path string) bool {
	if !strings.HasPrefix(path, "/") || !utf8.ValidString(path) {
		return false
	}
	for i := 1; i < len(path); i++ {
		if path[i] == '~' {
			i++
			if i == len(path) || (path[i] != '0' && path[i] != '1') {
				return false
			}
		}
	}
	return true
}

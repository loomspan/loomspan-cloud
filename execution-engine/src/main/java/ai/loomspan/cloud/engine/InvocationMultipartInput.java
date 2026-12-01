package ai.loomspan.cloud.engine;

import ai.loomspan.api.SkillReloadException;
import ai.loomspan.api.SkillReloader;
import jakarta.servlet.http.Part;
import org.springframework.core.io.ByteArrayResource;
import org.springframework.http.ContentDisposition;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

import java.io.IOException;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

import static ai.loomspan.cloud.engine.InvocationController.requireObject;
import static ai.loomspan.cloud.engine.InvocationController.requireText;

final class InvocationMultipartInput {
    private static final String REQUEST = "request";

    private InvocationMultipartInput() {}

    static Part requestPart(Collection<Part> parts) {
        Part metadata = null;
        for (Part part : parts) {
            if (!REQUEST.equals(part.getName())) {
                continue;
            }
            if (metadata != null) {
                throw new IllegalArgumentException("Duplicate multipart part named request");
            }
            disposition(part);
            metadata = part;
        }
        if (metadata == null || !MediaType.APPLICATION_JSON.equalsTypeAndSubtype(mediaType(metadata))) {
            throw new IllegalArgumentException("Expected an application/json multipart part named request");
        }
        return metadata;
    }

    static void apply(Collection<Part> parts, JsonNode files, Map<String, Object> input,
                      String namespace, String skill, SkillReloader reloader, JsonMapper mapper) throws IOException {
        var uploads = new LinkedHashMap<String, Upload>();
        for (Part part : parts) {
            if (REQUEST.equals(part.getName())) {
                continue;
            }
            String filename = disposition(part).getFilename();
            if (filename == null || filename.isEmpty()) {
                throw new IllegalArgumentException("Expected a filename for multipart part " + part.getName());
            }
            String contentType = singleHeader(part, HttpHeaders.CONTENT_TYPE);
            MediaType.parseMediaType(contentType);
            if (uploads.putIfAbsent(part.getName(), new Upload(part, filename, contentType)) != null) {
                throw new IllegalArgumentException("Duplicate multipart part named " + part.getName());
            }
        }
        if (files == null && uploads.isEmpty()) {
            return;
        }
        if (files == null || !files.isArray()) {
            throw new IllegalArgumentException("files must be an array of multipart file mappings");
        }
        var destinations = new Destination();
        for (JsonNode file : files) {
            requireObject(file, "files entry");
            String name = requireText(file.get("part"), "files.part");
            var upload = uploads.remove(name);
            if (upload == null) {
                throw new IllegalArgumentException("Missing or repeated multipart file reference: " + name);
            }
            destinations.add(requireText(file.get("path"), "files.path"), upload);
        }
        if (!uploads.isEmpty()) {
            throw new IllegalArgumentException("Unmapped multipart file part: " + uploads.keySet().iterator().next());
        }
        if (destinations.children.isEmpty()) {
            return;
        }
        // This metadata selects only a shape. The ordinary invoke owns execution admission.
        String schema;
        try {
            schema = reloader.snapshot(namespace).skill(skill)
                    .orElseThrow(() -> new IllegalArgumentException("No declared input shape for skill " + skill))
                    .inputSchema();
        } catch (SkillReloadException unavailable) {
            throw new IllegalArgumentException(unavailable.getMessage(), unavailable);
        }
        applyObject(input, mapper.readTree(schema), destinations);
    }

    private static ContentDisposition disposition(Part part) {
        var disposition = ContentDisposition.parse(singleHeader(part, HttpHeaders.CONTENT_DISPOSITION));
        if (!disposition.isFormData() || !part.getName().equals(disposition.getName())) {
            throw new IllegalArgumentException("Expected form-data disposition for multipart part " + part.getName());
        }
        return disposition;
    }

    private static MediaType mediaType(Part part) {
        return MediaType.parseMediaType(singleHeader(part, HttpHeaders.CONTENT_TYPE));
    }

    private static String singleHeader(Part part, String name) {
        var headers = part.getHeaders(name);
        if (headers.size() != 1) {
            throw new IllegalArgumentException("Expected one " + name + " header for multipart part " + part.getName());
        }
        return headers.iterator().next();
    }

    private static final class Destination {
        private final Map<String, Destination> children = new LinkedHashMap<>();
        private Upload upload;
        private String path;

        void add(String pointer, Upload value) {
            if (!pointer.startsWith("/")) {
                throw new IllegalArgumentException("Expected a non-root JSON Pointer for files.path");
            }
            Destination current = this;
            for (String segment : pointer.substring(1).split("/", -1)) {
                if (current.upload != null) {
                    throw new IllegalArgumentException("Multipart file destination overlaps another destination: " + pointer);
                }
                current = current.children.computeIfAbsent(decodeSegment(segment), ignored -> new Destination());
                if (current.path == null) {
                    current.path = pointer;
                }
            }
            if (current.upload != null || !current.children.isEmpty()) {
                throw new IllegalArgumentException("Duplicate or overlapping multipart file destination: " + pointer);
            }
            current.upload = value;
        }
    }

    private static String decodeSegment(String segment) {
        var decoded = new StringBuilder(segment.length());
        for (int i = 0; i < segment.length(); i++) {
            char character = segment.charAt(i);
            if (character == '~') {
                if (++i == segment.length()) {
                    throw new IllegalArgumentException("Invalid JSON Pointer escape in files.path");
                }
                character = switch (segment.charAt(i)) {
                    case '0' -> '~';
                    case '1' -> '/';
                    default -> throw new IllegalArgumentException("Invalid JSON Pointer escape in files.path");
                };
            }
            decoded.append(character);
        }
        return decoded.toString();
    }

    private static void applyObject(Map<String, Object> input, JsonNode schema, Destination destination) throws IOException {
        for (var entry : destination.children.entrySet()) {
            String key = entry.getKey();
            var property = schema.path("properties").path(key);
            if (property.isMissingNode()) {
                property = schema.path("additionalProperties");
            }
            input.put(key, applyAt(input.containsKey(key), input.get(key), property, entry.getValue()));
        }
    }

    private static void applyArray(List<Object> input, JsonNode schema, Destination destination) throws IOException {
        var ascending = new TreeMap<Integer, Destination>();
        for (var entry : destination.children.entrySet()) {
            ascending.put(arrayIndex(entry.getKey()), entry.getValue());
        }
        for (var entry : ascending.entrySet()) {
            int index = entry.getKey();
            var target = entry.getValue();
            if (index > input.size()) {
                throw new IllegalArgumentException("Multipart file destination leaves an array gap: " + target.path);
            }
            if (index == input.size()) {
                input.add(applyAt(false, null, schema.path("items"), target));
            } else {
                input.set(index, applyAt(true, input.get(index), schema.path("items"), target));
            }
        }
    }

    private static int arrayIndex(String value) {
        if (!value.matches("0|[1-9][0-9]*")) {
            throw new IllegalArgumentException("Invalid array index in multipart file destination: " + value);
        }
        try {
            return Integer.parseInt(value);
        } catch (NumberFormatException tooLarge) {
            throw new IllegalArgumentException("Array index exceeds the supported range: " + value, tooLarge);
        }
    }

    @SuppressWarnings("unchecked") // Every supplied container originated from the JSON input object.
    private static Object applyAt(boolean supplied, Object value, JsonNode schema, Destination destination) throws IOException {
        if (destination.upload != null) {
            if (supplied) {
                throw new IllegalArgumentException("Multipart file destination overwrites supplied input: " + destination.path);
            }
            return destination.upload.resource();
        }
        if (!supplied) {
            if (declaresType(schema, "object")) {
                value = new LinkedHashMap<String, Object>();
            } else if (declaresType(schema, "array")) {
                value = new ArrayList<Object>();
            }
        }
        if (value instanceof Map<?, ?> object) {
            applyObject((Map<String, Object>) object, schema, destination);
        } else if (value instanceof List<?> array) {
            applyArray((List<Object>) array, schema, destination);
        } else {
            throw new IllegalArgumentException("Multipart file destination requires an object or array parent: " + destination.path);
        }
        return value;
    }

    private static boolean declaresType(JsonNode schema, String type) {
        var declaration = schema.path("type");
        if (declaration.isArray()) {
            boolean match = false;
            for (JsonNode alternative : declaration) {
                if (!alternative.isString()) {
                    return false;
                }
                if (type.equals(alternative.stringValue())) {
                    match = true;
                } else if (!"null".equals(alternative.stringValue())) {
                    return false;
                }
            }
            return match;
        }
        return declaration.isString() && type.equals(declaration.stringValue());
    }

    private record Upload(Part part, String filename, String contentType) {
        FileResource resource() throws IOException {
            try (var stream = part.getInputStream()) {
                return new FileResource(stream.readAllBytes(), filename, contentType);
            }
        }
    }

    static final class FileResource extends ByteArrayResource {
        private final String filename;
        private final String contentType;

        FileResource(byte[] bytes, String filename, String contentType) {
            super(bytes);
            this.filename = filename;
            this.contentType = contentType;
        }

        @Override
        public String getFilename() {
            return filename;
        }

        String contentType() {
            return contentType;
        }
    }
}

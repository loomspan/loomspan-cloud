package ai.loomspan.cloud.engine.fixture;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.context.annotation.Profile;
import org.springframework.http.ContentDisposition;
import org.springframework.http.HttpHeaders;
import org.springframework.web.filter.OncePerRequestFilter;
import org.springframework.web.util.ContentCachingRequestWrapper;
import org.springframework.web.util.ContentCachingResponseWrapper;
import tools.jackson.core.JsonToken;
import tools.jackson.databind.DeserializationFeature;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectReader;
import tools.jackson.databind.json.JsonMapper;

import java.io.IOException;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;

/** Records selected fields from the real controller's serialized reply. */
@Profile("milestone-fixture")
final class MilestoneInvocationEvidence extends OncePerRequestFilter {
    private static final String PATH = "/internal/v1/invoke";
    private static final int PREFIX_BYTES = 4096;

    private final JsonMapper mapper;
    private final ObjectReader subtree;
    private final AtomicInteger calls = new AtomicInteger();

    MilestoneInvocationEvidence(JsonMapper mapper) {
        this.mapper = mapper;
        this.subtree = mapper.reader().without(DeserializationFeature.FAIL_ON_TRAILING_TOKENS);
    }

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        return !PATH.equals(request.getRequestURI()) || !"POST".equals(request.getMethod());
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws IOException, ServletException {
        int count = calls.incrementAndGet();
        System.out.println("MILESTONE_INVOKE_STARTED " + count);
        var incoming = new ContentCachingRequestWrapper(request, PREFIX_BYTES);
        var outgoing = new ContentCachingResponseWrapper(response);
        var evidence = new LinkedHashMap<String, Object>();
        boolean multipart = request.getContentType() != null && request.getContentType().startsWith("multipart/form-data");
        if (multipart) {
            recordMultipart(request, evidence);
        }
        chain.doFilter(incoming, outgoing);
        evidence.put("count", count);
        evidence.put("status", outgoing.getStatus());
        boolean hold = !multipart && requestMetadata(incoming.getContentAsByteArray(), evidence);
        byte[] reply = outgoing.getContentAsByteArray();
        if (reply.length != 0 && outgoing.getContentType() != null && outgoing.getContentType().startsWith("application/json")) {
            JsonNode body = mapper.readTree(reply);
            for (String key : new String[]{"sessionId", "result", "message", "issues"}) {
                if (body.has(key)) {
                    evidence.put(key, body.get(key));
                }
            }
        }
        System.out.println("MILESTONE_INVOKE_RESULT " + mapper.writeValueAsString(evidence));
        if (hold) {
            try {
                Thread.sleep(80_000);
            } catch (InterruptedException interrupted) {
                Thread.currentThread().interrupt();
                throw new ServletException("Milestone reply hold interrupted", interrupted);
            }
        }
        outgoing.copyBodyToResponse();
    }

    private void recordMultipart(HttpServletRequest request, Map<String, Object> evidence) {
        try {
            var files = new ArrayList<Map<String, Object>>();
            for (var part : request.getParts()) {
                if ("request".equals(part.getName())) {
                    try (var stream = part.getInputStream()) {
                        requestMetadata(stream.readNBytes(PREFIX_BYTES), evidence);
                    }
                    continue;
                }
                var file = new LinkedHashMap<String, Object>();
                file.put("part", part.getName());
                file.put("filename", ContentDisposition.parse(part.getHeader(HttpHeaders.CONTENT_DISPOSITION)).getFilename());
                file.put("contentType", part.getContentType());
                file.put("byteCount", part.getSize());
                files.add(file);
            }
            evidence.put("multipartFiles", files);
        } catch (IOException | ServletException | RuntimeException invalidPart) {
            // The Invoke route still observes the servlet parse outcome.
            evidence.put("requestMetadataIncomplete", true);
        }
    }

    private boolean requestMetadata(byte[] prefix, Map<String, Object> evidence) {
        // The Go client serializes its trusted envelope before input. Stop
        // there for large bodies, leaving the stream consumed by Java intact.
        try (var parser = mapper.tokenStreamFactory().createParser(prefix)) {
            if (parser.nextToken() != JsonToken.START_OBJECT) {
                return false;
            }
            while (parser.nextToken() == JsonToken.PROPERTY_NAME) {
                String key = parser.currentName();
                parser.nextToken();
                switch (key) {
                    case "namespace", "caller" -> evidence.put(key, subtree.readTree(parser));
                    case "input" -> {
                        return prefix.length < PREFIX_BYTES &&
                                "lost-reply".equals(subtree.readTree(parser).path("text").asString());
                    }
                    default -> parser.skipChildren();
                }
            }
        } catch (RuntimeException invalid) {
            // A truncated prefix cannot be used as fixture evidence.
            evidence.put("requestMetadataIncomplete", true);
        }
        return false;
    }
}

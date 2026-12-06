package ai.loomspan.cloud.engine;

import ai.loomspan.internal.observability.ObservabilityActivationCoordinator;
import ai.loomspan.internal.observability.web.ObservabilityApiKeyFilter;
import jakarta.servlet.DispatcherType;
import jakarta.servlet.Filter;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.boot.availability.ApplicationAvailability;
import org.springframework.boot.availability.ReadinessState;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.event.ContextClosedEvent;
import org.springframework.context.event.EventListener;
import org.springframework.core.Ordered;
import org.springframework.http.MediaType;
import tools.jackson.databind.json.JsonMapper;

import java.security.cert.CertificateException;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.security.cert.X509Certificate;
import java.util.Collections;
import java.util.EnumSet;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicBoolean;

@Configuration(proxyBeanMethods = false)
class EngineClientIdentityConfiguration {
    static final String MANAGEMENT_CLIENT_IDENTITY = "spiffe://loomspan-cloud/management/backend";
    static final String READINESS_CLIENT_IDENTITY = "spiffe://loomspan-cloud/engine/readiness";
    private static final String CERTIFICATES_ATTRIBUTE = "jakarta.servlet.request.X509Certificate";
    private static final int URI_GENERAL_NAME = 6;
    private static final String OBSERVABILITY = "/_loomspan/observability/v1";
    static final String EXPECTED_INSTANCE = "X-Loomspan-Expected-Instance-Id";
    static final String INSTANCE_MISMATCH = "X-Loomspan-Instance-Mismatch";
    static final String DELETION_PROBE = "X-Loomspan-Deletion-Probe";
    static final String DELETION_READY = "X-Loomspan-Deletion-Ready";
    static final String DELETION_ACTIVITY_TAIL = "X-Loomspan-Deletion-Activity-Tail";
    private final AtomicBoolean closing = new AtomicBoolean();
    private volatile boolean instanceMarkerWritten;

    @Bean
    FilterRegistrationBean<Filter> engineClientIdentityFilter(
            @Value("${loomspan-cloud.engine.management-client-uri:" + MANAGEMENT_CLIENT_IDENTITY + "}")
            String expectedIdentity, ApplicationAvailability availability,
            @Value("${loomspan-cloud.engine.termination-message-path:}") String terminationMessagePath,
            ObjectProvider<ObservabilityActivationCoordinator> activation, JsonMapper mapper) {
        if (expectedIdentity.isBlank() || expectedIdentity.equals(READINESS_CLIENT_IDENTITY)) {
            throw new IllegalArgumentException("loomspan-cloud.engine.management-client-uri must identify the management backend");
        }
        Path terminationMessage = terminationMessagePath.isEmpty() ? null : Path.of(terminationMessagePath);
        Filter filter = (request, response, chain) -> {
            var http = (HttpServletRequest) request;
            if (!hasIdentity(http, expectedIdentity) &&
                    !(hasIdentity(http, READINESS_CLIENT_IDENTITY) && isLocalSnapshot(http, availability))) {
                reject((HttpServletResponse) response);
                return;
            }
            if (terminationMessage != null && !instanceMarkerWritten && !writeInstanceMarker(terminationMessage, activation)) {
                ((HttpServletResponse) response).setStatus(HttpServletResponse.SC_SERVICE_UNAVAILABLE);
                return;
            }
            if ("POST".equals(http.getMethod())) {
                boolean invoking = isPath(http, InvocationController.PATH);
                if ((invoking || isPath(http, PublicationController.PUBLISH_PATH))
                        && !matchesInstance(http, (HttpServletResponse) response, activation, invoking, mapper)) {
                    return;
                }
            }
            chain.doFilter(request, response);
        };

        return registration("LoomspanCloudEngineClientIdentityFilter", filter, "/internal/v1", "/internal/v1/*",
                OBSERVABILITY, OBSERVABILITY + "/*");
    }

    private static boolean isPath(HttpServletRequest request, String path) {
        return path.equals(request.getServletPath()) || (request.getContextPath() + path).equals(request.getRequestURI());
    }

    private static boolean matchesInstance(HttpServletRequest request, HttpServletResponse response,
                                           ObjectProvider<ObservabilityActivationCoordinator> activation,
                                           boolean invoking, JsonMapper mapper) throws IOException {
        var values = Collections.list(request.getHeaders(EXPECTED_INSTANCE));
        UUID expected;
        try {
            if (values.size() != 1) {
                throw new IllegalArgumentException("Expected only one engine instance ID");
            }
            expected = NamespaceAdmissions.canonicalId(values.getFirst());
        } catch (IllegalArgumentException ex) {
            failMutation(response, invoking, mapper, HttpServletResponse.SC_BAD_REQUEST,
                    "Expected a canonical engine instance ID");
            return false;
        }
        var coordinator = activation.getIfAvailable();
        var runtime = coordinator == null ? null : coordinator.runtime().orElse(null);
        if (runtime == null || !coordinator.enabled()) {
            failMutation(response, invoking, mapper, HttpServletResponse.SC_SERVICE_UNAVAILABLE,
                    "The execution engine instance is unavailable");
            return false;
        }
        if (!expected.equals(runtime.instanceId())) {
            response.setHeader(INSTANCE_MISMATCH, "true");
            failMutation(response, invoking, mapper, invoking ? HttpServletResponse.SC_SERVICE_UNAVAILABLE : HttpServletResponse.SC_CONFLICT,
                    "The execution engine instance changed before dispatch");
            return false;
        }
        return true;
    }

    @Bean
    FilterRegistrationBean<Filter> deletionWitnessFilter(NamespaceAdmissions admissions,
            ObjectProvider<ObservabilityActivationCoordinator> activation,
            @Value("${loomspan-cloud.engine.management-client-uri:" + MANAGEMENT_CLIENT_IDENTITY + "}") String expectedIdentity) {
        Filter filter = (request, response, chain) -> {
            var http = (HttpServletRequest) request;
            var result = (HttpServletResponse) response;
            var selectors = Collections.list(http.getHeaders(DELETION_PROBE));
            if (selectors.size() == 1 && result.containsHeader(ObservabilityApiKeyFilter.INSTANCE_HEADER)
                    && hasIdentity(http, expectedIdentity)) {
                var selector = selectors.getFirst();
                var fields = selector.split(" ", -1);
                if (fields.length == 3 && deletionReady(admissions, fields)) {
                    result.setHeader(DELETION_READY, selector);
                    var coordinator = activation.getIfAvailable();
                    var runtime = coordinator == null ? null : coordinator.runtime().orElse(null);
                    if (runtime != null && runtime.namespaces().stream().anyMatch(namespace ->
                            fields[0].equals(namespace.namespace()) && fields[2].equals(namespace.publicationVersion())
                                    && namespace.priorGenerationsDrained())) {
                        // Sample after both admission fences. Earlier work can no longer append activity.
                        result.setHeader(DELETION_ACTIVITY_TAIL, Long.toString(runtime.replayBuffer().currentCursor()));
                    }
                }
            }
            chain.doFilter(request, response);
        };
        var registration = registration("LoomspanCloudDeletionWitnessFilter", filter, OBSERVABILITY + "/instance");
        registration.setDispatcherTypes(DispatcherType.REQUEST);
        // Run inside the pinned Framework API-key filter, whose order is -99.
        registration.setOrder(-98);
        return registration;
    }

    private static boolean deletionReady(NamespaceAdmissions admissions, String[] fields) {
        try {
            return admissions.ready(fields[0], NamespaceAdmissions.canonicalId(fields[1]), fields[2]);
        } catch (IllegalArgumentException invalidSelector) {
            return false;
        }
    }

    private synchronized boolean writeInstanceMarker(Path path, ObjectProvider<ObservabilityActivationCoordinator> activation) {
        if (instanceMarkerWritten) {
            return true;
        }
        var coordinator = activation.getIfAvailable();
        var runtime = coordinator == null ? null : coordinator.runtime().orElse(null);
        if (runtime == null || !coordinator.enabled()) {
            return false;
        }
        try {
            // Kubelet supplies the existing mount for this container incarnation.
            Files.writeString(path, "\nloomspan-console-instance=" + runtime.instanceId() + "\n",
                    StandardOpenOption.WRITE, StandardOpenOption.TRUNCATE_EXISTING);
            instanceMarkerWritten = true;
            return true;
        } catch (IOException ex) {
            return false;
        }
    }

    @Bean
    FilterRegistrationBean<Filter> readinessLeafScopeFilter(ApplicationAvailability availability) {
        Filter filter = (request, response, chain) -> {
            var http = (HttpServletRequest) request;
            if (hasIdentity(http, READINESS_CLIENT_IDENTITY) && !isLocalSnapshot(http, availability)) {
                reject((HttpServletResponse) response);
                return;
            }
            chain.doFilter(request, response);
        };
        return registration("LoomspanCloudReadinessLeafScopeFilter", filter, "/*");
    }

    private static FilterRegistrationBean<Filter> registration(String name, Filter filter, String... patterns) {
        var registration = new FilterRegistrationBean<>(filter);
        registration.setName(name);
        registration.addUrlPatterns(patterns);
        registration.setDispatcherTypes(EnumSet.allOf(DispatcherType.class));
        registration.setAsyncSupported(true);
        registration.setOrder(Ordered.HIGHEST_PRECEDENCE);
        return registration;
    }

    @EventListener
    void stopReadiness(ContextClosedEvent event) {
        closing.set(true);
    }

    private boolean isLocalSnapshot(HttpServletRequest request, ApplicationAvailability availability) {
        return request.getDispatcherType() == DispatcherType.REQUEST && "GET".equals(request.getMethod())
                && "127.0.0.1".equals(request.getRemoteAddr())
                && (request.getContextPath() + OBSERVABILITY + "/instance").equals(request.getRequestURI())
                && request.getQueryString() == null && !closing.get()
                && availability.getReadinessState() == ReadinessState.ACCEPTING_TRAFFIC;
    }

    private static void reject(HttpServletResponse response) throws java.io.IOException {
        fail(response, HttpServletResponse.SC_FORBIDDEN, "Authenticated Loomspan management identity required");
    }

    private static void fail(HttpServletResponse response, int status, String message) throws IOException {
        response.setStatus(status);
        response.setContentType("text/plain;charset=UTF-8");
        response.getWriter().write(message);
    }

    private static void failMutation(HttpServletResponse response, boolean invoking, JsonMapper mapper,
                                     int status, String message) throws IOException {
        if (!invoking) {
            fail(response, status, message);
            return;
        }
        response.setStatus(status);
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        mapper.writeValue(response.getOutputStream(), Map.of("message", message));
    }

    private static boolean hasIdentity(HttpServletRequest request, String identity) {
        if (!request.isSecure() || !(request.getAttribute(CERTIFICATES_ATTRIBUTE) instanceof X509Certificate[] chain)
                || chain.length == 0 || chain[0] == null) {
            return false;
        }
        try {
            var leaf = chain[0];
            leaf.checkValidity();
            var names = leaf.getSubjectAlternativeNames();
            return names != null && names.stream().anyMatch(name ->
                    name.size() == 2 && Integer.valueOf(URI_GENERAL_NAME).equals(name.get(0))
                            && identity.equals(name.get(1)));
        } catch (CertificateException ex) {
            return false;
        }
    }
}

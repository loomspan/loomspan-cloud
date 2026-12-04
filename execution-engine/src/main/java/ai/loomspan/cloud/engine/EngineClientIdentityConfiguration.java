package ai.loomspan.cloud.engine;

import ai.loomspan.internal.observability.ObservabilityActivationCoordinator;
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

import java.security.cert.CertificateException;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.security.cert.X509Certificate;
import java.util.EnumSet;
import java.util.concurrent.atomic.AtomicBoolean;

@Configuration(proxyBeanMethods = false)
class EngineClientIdentityConfiguration {
    static final String MANAGEMENT_CLIENT_IDENTITY = "spiffe://loomspan-cloud/management/backend";
    static final String READINESS_CLIENT_IDENTITY = "spiffe://loomspan-cloud/engine/readiness";
    private static final String CERTIFICATES_ATTRIBUTE = "jakarta.servlet.request.X509Certificate";
    private static final int URI_GENERAL_NAME = 6;
    private static final String OBSERVABILITY = "/_loomspan/observability/v1";
    private final AtomicBoolean closing = new AtomicBoolean();
    private volatile boolean instanceMarkerWritten;

    @Bean
    FilterRegistrationBean<Filter> engineClientIdentityFilter(
            @Value("${loomspan.cloud.engine.management-client-uri:" + MANAGEMENT_CLIENT_IDENTITY + "}")
            String expectedIdentity, ApplicationAvailability availability,
            @Value("${loomspan.cloud.engine.termination-message-path:}") String terminationMessagePath,
            ObjectProvider<ObservabilityActivationCoordinator> activation) {
        if (expectedIdentity.isBlank() || expectedIdentity.equals(READINESS_CLIENT_IDENTITY)) {
            throw new IllegalArgumentException("loomspan.cloud.engine.management-client-uri must identify the management backend");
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
            chain.doFilter(request, response);
        };

        return registration("LoomspanCloudEngineClientIdentityFilter", filter, "/internal/v1", "/internal/v1/*",
                OBSERVABILITY, OBSERVABILITY + "/*");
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
        response.setStatus(HttpServletResponse.SC_FORBIDDEN);
        response.setContentType("text/plain;charset=UTF-8");
        response.getWriter().write("Authenticated Loomspan management identity required");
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

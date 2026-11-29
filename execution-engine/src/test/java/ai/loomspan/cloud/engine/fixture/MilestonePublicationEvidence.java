package ai.loomspan.cloud.engine.fixture;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Profile;
import org.springframework.web.filter.OncePerRequestFilter;
import org.springframework.web.util.ContentCachingResponseWrapper;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.NoSuchFileException;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.util.concurrent.TimeUnit;

/** Controls one exchange in the disposable acceptance engine. */
@Profile("milestone-fixture")
@ConditionalOnProperty(name = "loomspan.milestone.publication-recovery", havingValue = "true")
final class MilestonePublicationEvidence extends OncePerRequestFilter {
    private static final String PREFIX = "/internal/v1/";

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        return !"POST".equals(request.getMethod()) ||
                !(request.getRequestURI().equals(PREFIX + "validate") || request.getRequestURI().equals(PREFIX + "publish"));
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws IOException, ServletException {
        String operation = request.getRequestURI().substring(PREFIX.length());
        System.out.println("MILESTONE_PUBLICATION_CALL " + operation);
        Path control = Path.of("/tmp/loomspan-fixture-" + operation);
        Path claimed;
        try {
            claimed = Files.move(control, Path.of(control + ".claimed"), StandardCopyOption.ATOMIC_MOVE);
        } catch (NoSuchFileException unattended) {
            chain.doFilter(request, response);
            return;
        }
        Path release = Path.of(control + ".release");
        try {
            String mode = Files.readString(claimed).strip();
            if ("before".equals(mode) && !awaitRelease(operation, mode, response, release)) {
                return;
            }
            if ("after".equals(mode)) {
                ContentCachingResponseWrapper outgoing = new ContentCachingResponseWrapper(response);
                chain.doFilter(request, outgoing);
                if (awaitRelease(operation, mode, response, release)) {
                    outgoing.copyBodyToResponse();
                }
                return;
            }
            chain.doFilter(request, response);
        } finally {
            Files.deleteIfExists(release);
            Files.deleteIfExists(claimed);
        }
    }

    private boolean awaitRelease(String operation, String mode, HttpServletResponse response, Path release)
            throws IOException, ServletException {
        System.out.printf("MILESTONE_PUBLICATION_GATE %s %s %d%n", operation, mode, response.getStatus());
        long expires = System.nanoTime() + TimeUnit.SECONDS.toNanos(110);
        try {
            while (System.nanoTime() < expires) {
                if (Files.exists(release)) {
                    if ("reject".equals(Files.readString(release).strip())) {
                        response.setStatus(503);
                        return false;
                    }
                    return true;
                }
                Thread.sleep(25);
            }
        } catch (InterruptedException interrupted) {
            Thread.currentThread().interrupt();
            throw new ServletException("Milestone publication gate interrupted", interrupted);
        }
        throw new ServletException("Milestone publication gate expired");
    }
}

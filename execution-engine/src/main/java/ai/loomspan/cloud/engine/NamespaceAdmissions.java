package ai.loomspan.cloud.engine;

import org.springframework.stereotype.Component;

import java.util.HashMap;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;

@Component
final class NamespaceAdmissions {
    private final Map<String, Namespace> namespaces = new ConcurrentHashMap<>();

    void activate(PublicationMetadata metadata, Runnable publish) {
        namespaces.computeIfAbsent(metadata.namespace(), ignored -> new Namespace()).activate(metadata, publish);
    }

    Ingress admit(String namespace, UUID creation) {
        var current = namespaces.get(namespace);
        return current == null ? null : current.admit(creation);
    }

    boolean ready(String namespace, UUID creation, String version) {
        var current = namespaces.get(namespace);
        return current != null && current.ready(creation, version);
    }

    interface Ingress extends AutoCloseable {
        @Override
        void close();
    }

    static UUID canonicalId(String value) {
        UUID id = UUID.fromString(value);
        if (!id.toString().equals(value)) {
            throw new IllegalArgumentException("Expected a canonical UUID");
        }
        return id;
    }

    private static final class Namespace {
        private final Map<UUID, Creation> sealed = new HashMap<>();
        private Creation active;
        private Creation retiring;

        synchronized void activate(PublicationMetadata metadata, Runnable publish) {
            UUID id = metadata.creationId();
            if (sealed.containsKey(id) || (active != null && !active.id.equals(id))) {
                throw new IllegalArgumentException("Application creation is sealed or no longer current");
            }
            if (retiring != null && retiring.inFlight != 0) {
                throw new IllegalArgumentException("The previous application creation still has admitted invocations");
            }
            var creation = active == null ? new Creation(id) : active;
            publish.run();
            if (metadata.deletion()) {
                creation.emptyVersion = metadata.publicationVersion();
                sealed.put(id, creation);
                retiring = creation;
                active = null;
            } else {
                active = creation;
            }
        }

        synchronized Ingress admit(UUID id) {
            if (active == null || !active.id.equals(id)) {
                return null;
            }
            var creation = active;
            creation.inFlight++;
            return () -> release(creation);
        }

        private synchronized void release(Creation creation) {
            creation.inFlight--;
        }

        synchronized boolean ready(UUID id, String version) {
            var creation = sealed.get(id);
            return creation != null && creation.inFlight == 0 && version.equals(creation.emptyVersion);
        }
    }

    private static final class Creation {
        private final UUID id;
        private String emptyVersion;
        private int inFlight;

        Creation(UUID id) {
            this.id = id;
        }
    }
}

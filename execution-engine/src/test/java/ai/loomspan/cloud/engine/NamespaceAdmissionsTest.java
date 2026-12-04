package ai.loomspan.cloud.engine;

import org.junit.jupiter.api.Test;

import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class NamespaceAdmissionsTest {
    @Test
    void sealRetainsTheIdentityOfHeldIngressAndRejectsLateActivation() {
        var admissions = new NamespaceAdmissions();
        var old = UUID.randomUUID();
        var replacement = UUID.randomUUID();
        var other = UUID.randomUUID();
        var activations = new AtomicInteger();
        var oldPublication = new PublicationMetadata("sales", null, "first", Map.of(), old, false);
        var latePublication = new PublicationMetadata("sales", null, "late", Map.of(), old, false);
        var empty = new PublicationMetadata("sales", null, "empty", Map.of(), old, true);
        var replacementPublication = new PublicationMetadata("sales", null, "replacement", Map.of(), replacement, false);

        admissions.activate(oldPublication, activations::incrementAndGet);
        admissions.activate(new PublicationMetadata("other", null, "other", Map.of(), other, false), () -> {});
        try (var ingress = admissions.admit("sales", old); var independent = admissions.admit("other", other)) {
            assertThat(ingress).isNotNull();
            assertThat(independent).isNotNull();
            admissions.activate(empty, activations::incrementAndGet);
            assertThat(admissions.ready("sales", old, "empty")).isFalse();
            assertThat(admissions.admit("sales", old)).isNull();
            assertThatThrownBy(() -> admissions.activate(replacementPublication, activations::incrementAndGet))
                    .hasMessageContaining("admitted invocations");
            assertThatThrownBy(() -> admissions.activate(latePublication, activations::incrementAndGet))
                    .hasMessageContaining("sealed");
        }
        assertThat(admissions.ready("sales", old, "empty")).isTrue();
        assertThat(admissions.ready("sales", replacement, "empty")).isFalse();
        assertThat(admissions.ready("sales", old, "late")).isFalse();
        admissions.activate(replacementPublication, activations::incrementAndGet);
        try (var ingress = admissions.admit("sales", replacement)) {
            assertThat(ingress).isNotNull();
            assertThat(admissions.admit("sales", old)).isNull();
            assertThat(admissions.ready("sales", old, "empty")).isTrue();
        }
        assertThatThrownBy(() -> admissions.activate(latePublication, activations::incrementAndGet))
                .hasMessageContaining("sealed");
        assertThat(activations.get()).isEqualTo(3);
    }
}

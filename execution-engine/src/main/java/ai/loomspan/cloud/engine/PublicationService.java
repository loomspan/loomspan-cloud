package ai.loomspan.cloud.engine;

import ai.loomspan.api.NamespaceVisibility;
import ai.loomspan.api.PreparedSkillUpdate;
import ai.loomspan.api.SkillKind;
import ai.loomspan.api.SkillReloader;
import ai.loomspan.api.SkillValidationIssue;
import ai.loomspan.api.ValidatedSkill;
import com.fasterxml.jackson.annotation.JsonInclude;
import org.springframework.stereotype.Service;

import java.util.ArrayList;
import java.util.List;
import java.util.function.Supplier;

@Service
final class PublicationService {
    private final SkillReloader reloader;
    private final TenantVertexPolicy vertexPolicy;
    private final NamespaceAdmissions admissions;

    PublicationService(SkillReloader reloader, TenantVertexPolicy vertexPolicy, NamespaceAdmissions admissions) {
        this.reloader = reloader;
        this.vertexPolicy = vertexPolicy;
        this.admissions = admissions;
    }

    ValidationReport validate(AdaptedPublication pack, PublicationMetadata metadata) {
        var configuration = PublicationConfiguration.compose(pack.executionYaml(), metadata.settings());
        var authoredIssues = vertexPolicy.checkAuthored(configuration);
        var checked = reloader.validate(metadata.namespace(), pack.skills(), configuration, NamespaceVisibility.PRIVATE);
        var issues = new ArrayList<>(authoredIssues);
        issues.addAll(checked.issues());
        boolean valid = issues.stream().noneMatch(issue -> issue.severity() == SkillValidationIssue.Severity.ERROR);
        return new ValidationReport(valid, issues.stream().map(ValidationIssue::from).toList(),
                valid ? checked.skills().stream().map(CheckedSkill::from).toList() : List.of());
    }

    void publish(AdaptedPublication pack, PublicationMetadata metadata) {
        if (metadata.deletion() && (!pack.skills().isEmpty() || !metadata.variableValues().isEmpty())) {
            throw new IllegalArgumentException("Application deletion requires a zero-skill publication with no variables");
        }
        var configuration = PublicationConfiguration.compose(pack.executionYaml(), metadata.settings());
        vertexPolicy.requireEffective(metadata.namespace(), configuration, metadata.variableValues());
        Supplier<PreparedSkillUpdate> prepare = () -> reloader.prepare(metadata.namespace(),
                metadata.publicationVersion(), pack.skills(), configuration, NamespaceVisibility.PRIVATE,
                metadata.variableValues());
        if (metadata.deletion()) {
            admissions.activate(metadata, () -> {
                // A late publication could otherwise change the base generation
                // after preparing the empty update and before its activation.
                try (var prepared = prepare.get()) {
                    reloader.publish(prepared);
                }
            });
            return;
        }
        try (var prepared = prepare.get()) {
            admissions.activate(metadata, () -> reloader.publish(prepared));
        }
    }

    record ValidationReport(boolean valid, List<ValidationIssue> issues, List<CheckedSkill> skills) {}

    @JsonInclude(JsonInclude.Include.NON_NULL)
    record ValidationIssue(SkillValidationIssue.Severity severity, String sourceName, String message,
                           String skillName, String fieldPath) {
        static ValidationIssue from(SkillValidationIssue issue) {
            String source = "<configuration>".equals(issue.sourceName())
                    ? PublicationConfiguration.SOURCE : issue.sourceName();
            return new ValidationIssue(issue.severity(), source, issue.message(), issue.skillName(), issue.fieldPath());
        }
    }

    record CheckedSkill(String namespace, String localName, SkillKind kind) {
        static CheckedSkill from(ValidatedSkill skill) {
            return new CheckedSkill(skill.namespace(), skill.localName(), skill.kind());
        }
    }
}
